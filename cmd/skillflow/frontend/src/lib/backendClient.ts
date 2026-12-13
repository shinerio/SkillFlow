export type BackendClientConfig = {
  baseUrl: string
  token: string
}

export class BackendClientError extends Error {
  status: number

  constructor(message: string, status = 500) {
    super(message)
    this.name = 'BackendClientError'
    this.status = status
  }
}

type GetConfigFn = () => Promise<BackendClientConfig>
type FetchFn = typeof fetch

type CreateBackendClientOptions = {
  getConfig?: GetConfigFn
  fetchImpl?: FetchFn
  /** Retry backoff for the initial config resolution; injectable for tests. */
  configRetryDelaysMs?: number[]
}

// The daemon may still be starting when the UI makes its first call
// (endpoint file not written yet). Retry briefly instead of failing the
// page permanently.
const DEFAULT_CONFIG_RETRY_DELAYS_MS = [150, 300, 600, 1200, 2400]

const delay = (ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms))

function normalizeClientConfig(input: BackendClientConfig): BackendClientConfig {
  const baseUrl = typeof input?.baseUrl === 'string' ? input.baseUrl.trim().replace(/\/+$/, '') : ''
  const token = typeof input?.token === 'string' ? input.token.trim() : ''
  if (!baseUrl) {
    throw new BackendClientError('backend client config unavailable')
  }
  return { baseUrl, token }
}

function defaultGetConfig(): Promise<BackendClientConfig> {
  // Browsers authenticate with an HttpOnly session cookie; no token is
  // exposed to JavaScript in web mode.
  if (!(window as any).go?.main?.App) {
    return Promise.resolve({ baseUrl: window.location.origin, token: '' })
  }
  return (window as any).go.main.App.GetBackendClientConfig()
}

export function createBackendClient(options: CreateBackendClientOptions = {}) {
  const getConfig = options.getConfig ?? defaultGetConfig
  const fetchImpl = options.fetchImpl ?? fetch
  const configRetryDelaysMs = options.configRetryDelaysMs ?? DEFAULT_CONFIG_RETRY_DELAYS_MS
  let configPromise: Promise<BackendClientConfig> | null = null

  async function resolveConfigWithRetry(): Promise<BackendClientConfig> {
    let lastError: unknown
    for (let attempt = 0; attempt <= configRetryDelaysMs.length; attempt++) {
      try {
        return normalizeClientConfig(await getConfig())
      } catch (error) {
        lastError = error
        if (attempt < configRetryDelaysMs.length) {
          await delay(configRetryDelaysMs[attempt])
        }
      }
    }
    throw lastError
  }

  async function loadConfig(): Promise<BackendClientConfig> {
    if (!configPromise) {
      configPromise = resolveConfigWithRetry().catch(error => {
        // Never cache a rejection: a transient startup failure must not
        // poison every later invoke until the webview reloads.
        configPromise = null
        throw error
      })
    }
    return configPromise
  }

  async function invoke<T>(method: string, ...params: unknown[]): Promise<T> {
    const config = await loadConfig()
    let response: Response
    try {
      response = await fetchImpl(`${config.baseUrl}/invoke`, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...(config.token ? { 'X-SkillFlow-Token': config.token } : {}),
        },
        body: JSON.stringify({
          method,
          params,
        }),
      })
    } catch (error) {
      // The daemon may have restarted with a new endpoint; drop the cached
      // config so the next invoke re-resolves it.
      configPromise = null
      throw error
    }

    const rawText = await response.text()
    let payload: { ok?: boolean; result?: T; error?: string } | null = null
    if (rawText.trim()) {
      try {
        payload = JSON.parse(rawText)
      } catch {
        throw new BackendClientError(rawText, response.status)
      }
    }

    if (response.status === 401 && !config.token) {
      window.dispatchEvent(new Event('skillflow:unauthorized'))
    }
    if (!response.ok) {
      throw new BackendClientError(payload?.error?.trim() || `backend status ${response.status}`, response.status)
    }
    if (!payload?.ok) {
      throw new BackendClientError(payload?.error?.trim() || 'backend call failed', response.status)
    }
    return payload.result as T
  }

  return {
    invoke,
  }
}

export const backendClient = createBackendClient()

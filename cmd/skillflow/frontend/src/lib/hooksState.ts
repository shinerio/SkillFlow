import type { AgentHookOverride, HookDefinition, HookEvent, HookSummary } from './backend'

export const MAX_HOOK_SCRIPT_BYTES = 512 * 1024 // 512 KiB

export const HOOK_EVENTS: HookEvent[] = [
  'session_start',
  'session_end',
  'user_prompt_submit',
  'pre_tool_use',
  'post_tool_use',
  'permission_request',
  'stop',
  'error',
]

export const CAPABILITY_OPTIONS = [
  { id: 'shell', label: 'shell' },
  { id: 'file_write', label: 'file_write' },
  { id: 'file_read', label: 'file_read' },
  { id: 'mcp', label: 'mcp' },
]

export const OVERRIDE_AGENT_KINDS = [
  'claude-code',
  'opencode',
  'antigravity',
  'codex',
  'copilot',
  'openclaw',
  'custom',
]

export function defaultDryRunStdin(ev: HookEvent): string {
  switch (ev) {
    case 'pre_tool_use':
      return JSON.stringify({
        hook_event_name: 'PreToolUse',
        tool_name: 'Bash',
        tool_input: { command: 'echo hello', file_path: 'example.go', content: 'package main' },
      }, null, 2)
    case 'post_tool_use':
      return JSON.stringify({
        hook_event_name: 'PostToolUse',
        tool_name: 'Write',
        tool_input: { file_path: 'example.go', content: 'package main' },
      }, null, 2)
    case 'user_prompt_submit':
      return JSON.stringify({ hook_event_name: 'UserPromptSubmit', prompt: 'Refactor this module' }, null, 2)
    case 'permission_request':
      return JSON.stringify({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'git status' } }, null, 2)
    case 'session_start':
      return JSON.stringify({ hook_event_name: 'SessionStart', session_id: 'dry-run-session' }, null, 2)
    case 'session_end':
      return JSON.stringify({ hook_event_name: 'SessionEnd', session_id: 'dry-run-session' }, null, 2)
    case 'stop':
      return JSON.stringify({ hook_event_name: 'Stop', session_id: 'dry-run-session', reason: 'completed' }, null, 2)
    case 'error':
      return JSON.stringify({ hook_event_name: 'PostToolUseFailure', tool_name: 'Bash', error: 'exit status 1' }, null, 2)
    default:
      return JSON.stringify({ hook_event_name: ev, session_id: 'dry-run-session' }, null, 2)
  }
}

export function emptyHookDraft(): HookDefinition {
  return {
    id: '',
    name: '',
    description: '',
    category: 'General',
    enabled: true,
    event: 'pre_tool_use',
    matcher: { capabilities: ['shell'], pattern: '' },
    handler: { type: 'command', command: '', timeoutSec: 10, failClosed: false },
    env: {},
    secretEnvKeys: [],
    secretHeaderKeys: [],
    agentOverrides: {},
    tags: [],
  }
}

export type HookKVRow = {
  id: string
  key: string
  value: string
  keyLocked: boolean
}

let kvRowSeq = 0

export function createKVRow(key = '', value = '', keyLocked = false): HookKVRow {
  kvRowSeq += 1
  return {
    id: `kv-${kvRowSeq}`,
    key,
    value,
    keyLocked,
  }
}

const HOOK_ENV_KEY_RE = /^[A-Za-z_][A-Za-z0-9_]*$/

export function isValidHookEnvKey(key: string): boolean {
  return HOOK_ENV_KEY_RE.test(key)
}

export function mapToKVRows(
  map?: Record<string, string>,
  fallbackLockedKeys?: readonly string[],
): HookKVRow[] {
  const keys = new Set<string>()
  if (map) {
    for (const k of Object.keys(map)) {
      keys.add(k)
    }
  }
  if (fallbackLockedKeys) {
    for (const k of fallbackLockedKeys) {
      if (k) keys.add(k)
    }
  }
  return Array.from(keys)
    .sort((a, b) => a.localeCompare(b))
    .map(k => createKVRow(k, map?.[k] ?? '', true))
}

export function kvRowsToMap(
  rows: readonly HookKVRow[],
  options?: { isEnvKey?: boolean; caseInsensitiveKeys?: boolean },
): {
  map: Record<string, string>
  emptyKeyRows: number[]
  invalidKeys: string[]
  duplicateKeys: string[]
} {
  const map: Record<string, string> = {}
  const seen = new Set<string>()
  const emptyKeyRows: number[] = []
  const invalidKeys: string[] = []
  const duplicateKeys: string[] = []

  rows.forEach((row, idx) => {
    const rawKey = row.key
    const trimmedKey = rawKey.trim()
    if (!trimmedKey && row.value.trim() === '') {
      return
    }
    if (!trimmedKey) {
      emptyKeyRows.push(idx + 1)
      return
    }
    if (options?.isEnvKey && !isValidHookEnvKey(rawKey)) {
      invalidKeys.push(rawKey)
      return
    }
    const normKey = options?.caseInsensitiveKeys ? trimmedKey.toLowerCase() : trimmedKey
    if (seen.has(normKey)) {
      duplicateKeys.push(trimmedKey)
      return
    }
    seen.add(normKey)
    map[options?.isEnvKey ? rawKey : trimmedKey] = row.value
  })

  return { map, emptyKeyRows, invalidKeys, duplicateKeys }
}

export function kvToText(map?: Record<string, string>): string {
  if (!map) return ''
  return Object.entries(map)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([k, v]) => `${k}=${v}`)
    .join('\n')
}

export function parseKVText(raw: string): { map: Record<string, string>; invalidLines: number[] } {
  const map: Record<string, string> = {}
  const invalidLines: number[] = []
  const lines = raw.split('\n')
  for (let i = 0; i < lines.length; i++) {
    const trimmed = lines[i].trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const idx = trimmed.indexOf('=')
    if (idx <= 0) {
      invalidLines.push(i + 1)
      continue
    }
    const key = trimmed.slice(0, idx).trim()
    const val = trimmed.slice(idx + 1).trim()
    if (!key) {
      invalidLines.push(i + 1)
      continue
    }
    map[key] = val
  }
  return { map, invalidLines }
}

export function textToKV(raw: string): Record<string, string> {
  return parseKVText(raw).map
}

export function validateUploadedScriptContent(
  fileName: string,
  sizeBytes: number,
  textContent: string,
): { ok: true } | { ok: false; reason: 'invalid_name' | 'too_large' | 'binary' } {
  const trimmed = (fileName ?? '').trim()
  if (!trimmed || trimmed.includes('/') || trimmed.includes('\\') || trimmed.includes('..')) {
    return { ok: false, reason: 'invalid_name' }
  }
  if (sizeBytes > MAX_HOOK_SCRIPT_BYTES) {
    return { ok: false, reason: 'too_large' }
  }
  if (textContent.includes('\0')) {
    return { ok: false, reason: 'binary' }
  }
  return { ok: true }
}

export function filterHooksList(
  hooks: readonly HookSummary[],
  search: string,
  selectedCategory: string,
): HookSummary[] {
  const q = search.trim().toLowerCase()
  return hooks.filter((h) => {
    if (selectedCategory !== '__all__' && h.category !== selectedCategory) return false
    if (!q) return true
    return [h.name, h.id, h.description, h.event, h.category, ...(h.tags ?? [])]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
      .includes(q)
  })
}

export function pickNextSelectedHookID(
  hooks: readonly { id: string }[],
  currentID: string | null,
  isCreating: boolean,
): string | null {
  if (isCreating) return null
  if (currentID && hooks.some(h => h.id === currentID)) return currentID
  return hooks.length > 0 ? hooks[0].id : null
}

export function cleanAgentOverrides(
  overrides?: Record<string, AgentHookOverride>,
): Record<string, AgentHookOverride> | undefined {
  if (!overrides) return undefined
  const out: Record<string, AgentHookOverride> = {}
  for (const [k, v] of Object.entries(overrides)) {
    const key = k.trim().toLowerCase()
    if (!key || !v) continue
    const next: AgentHookOverride = {}
    if (v.enabled !== undefined) next.enabled = v.enabled
    if (v.event) next.event = v.event
    if (v.command?.trim()) next.command = v.command.trim()
    if (v.matcher && ((v.matcher.capabilities?.length ?? 0) > 0 || (v.matcher.pattern ?? '').trim())) {
      next.matcher = {
        capabilities: v.matcher.capabilities?.length ? v.matcher.capabilities : undefined,
        pattern: (v.matcher.pattern ?? '').trim() || undefined,
      }
    }
    if (Object.keys(next).length > 0) {
      out[key] = next
    }
  }
  return Object.keys(out).length > 0 ? out : undefined
}

import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { isWeb, shell } from '../lib/shell'
import { backendClient } from '../lib/backendClient'
import { Plus, Trash2, Settings, Globe, FolderOpen, RefreshCw, Sun, Moon, Sparkles, Check, Activity } from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { toast } from '@/components/liquid-glass/glass-toast'
import { ToolIcon } from '../config/toolIcons'
import { useThemeContext } from '../contexts/ThemeContext'
import { type Theme } from '../hooks/useTheme'
import { useLanguage } from '../contexts/LanguageContext'
import type { TranslationKey } from '../i18n'
import { orderCloudProviders } from '../lib/cloudProviderOrder'
import { DEFAULT_PROXY_TEST_URL, buildProxyConnectionPayload } from '../lib/proxyConnection'
import { buildSettingsPathRows } from '../lib/settingsPaths'
import { buildCustomAgentProfile, createEmptyCustomAgentDraft, validateCustomAgentDraft } from '../lib/agentSettings'
import { normalizeSkillInstallMode } from '../lib/skillInstall'
import { GetConfig, SaveConfig, ListCloudProviders, CheckAppUpdateAndNotify, TestProxyConnection } from '../lib/backend'

type WebAccessInfo = { source: string; configured: boolean; loopbackOnly: boolean; tls: boolean }

function WebAccessSection() {
  const { t } = useLanguage()
  const [info, setInfo] = useState<WebAccessInfo | null>(null)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    backendClient.invoke<WebAccessInfo>('GetWebAccessSettings').then(setInfo).catch(() => setInfo(null))
  }, [])

  const managed = info?.source === 'env' || info?.source === 'file'
  const sourceKey = `web.access.source.${info?.source ?? 'none'}` as TranslationKey

  const save = async () => {
    if (next !== confirm) {
      setMessage(t('web.access.confirm'))
      return
    }
    setBusy(true)
    setMessage('')
    try {
      await backendClient.invoke<void>('SetWebAccessToken', [current, next])
      setMessage(t('web.access.updated'))
      setCurrent('')
      setNext('')
      setConfirm('')
    } catch (error) {
      setMessage(String(error instanceof Error ? error.message : error))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="rounded-lg p-4 space-y-3" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}>
      <p className="text-sm font-medium">{t('web.access.title')}</p>
      <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
        {t('web.access.source')}: {t(sourceKey)} · {info?.loopbackOnly ? t('web.access.loopback') : info?.tls ? 'HTTPS' : t('web.access.unencrypted')}
      </p>
      {!managed && (
        <div className="flex flex-wrap gap-2">
          <GlassInput
            size="md"
            type="password"
            value={current}
            onValueChange={value => setCurrent(value)}
            placeholder={t('web.access.current')}
            clearLabel={t('common.clear')}
            className="min-w-[140px] flex-1 w-auto"
            inputClassName="font-mono"
          />
          <GlassInput
            size="md"
            type="password"
            value={next}
            onValueChange={value => setNext(value)}
            placeholder={t('web.access.new')}
            clearLabel={t('common.clear')}
            className="min-w-[140px] flex-1 w-auto"
            inputClassName="font-mono"
          />
          <GlassInput
            size="md"
            type="password"
            value={confirm}
            onValueChange={value => setConfirm(value)}
            placeholder={t('web.access.confirm')}
            clearLabel={t('common.clear')}
            className="min-w-[140px] flex-1 w-auto"
            inputClassName="font-mono"
          />
          <GlassButton
            size="md"
            material="tinted"
            className="bg-[var(--btn-primary-bg)] text-white"
            onClick={save}
            disabled={busy || !next}
          >
            {busy ? t('common.saving') : t('web.access.change')}
          </GlassButton>
        </div>
      )}
      {managed && <p className="text-xs" style={{ color: 'var(--color-warning)' }}>{t('web.access.managed')}</p>}
      {message && <p className="text-xs">{message}</p>}
    </div>
  )
}

type Tab = 'agents' | 'cloud' | 'general' | 'network'
type ProxyMode = 'none' | 'system' | 'manual'

type ThemePreviewPalette = {
  shell: string
  sidebar: string
  sidebarSelection: string
  search: string
  panel: string
  accent: string
  accentGlow: string
  text: string
  textMuted: string
  divider: string
}

type ThemeOption = {
  id: Theme
  label: string
  tone: string
  description: string
  icon: ReactNode
  preview: ThemePreviewPalette
}

const CLOUD_PROVIDER_LABEL_KEYS: Record<string, TranslationKey> = {
  aliyun: 'settings.cloudProviderAliyun',
  aws: 'settings.cloudProviderAws',
  google: 'settings.cloudProviderGoogle',
  azure: 'settings.cloudProviderAzure',
  tencent: 'settings.cloudProviderTencent',
  huawei: 'settings.cloudProviderHuawei',
  git: 'settings.cloudProviderGit',
}

const CLOUD_FIELD_LABEL_KEYS: Record<string, Record<string, TranslationKey>> = {
  aliyun: {
    access_key_id: 'settings.cloudFieldAccessKeyId',
    access_key_secret: 'settings.cloudFieldAccessKeySecret',
    endpoint: 'settings.cloudFieldEndpoint',
  },
  aws: {
    access_key_id: 'settings.cloudFieldAccessKeyId',
    secret_access_key: 'settings.cloudFieldSecretAccessKey',
    region: 'settings.cloudFieldRegion',
  },
  google: {
    service_account_json: 'settings.cloudFieldServiceAccountJson',
  },
  azure: {
    account_name: 'settings.cloudFieldAccountName',
    account_key: 'settings.cloudFieldAccountKey',
    service_url: 'settings.cloudFieldServiceUrl',
  },
  tencent: {
    secret_id: 'settings.cloudFieldSecretId',
    secret_key: 'settings.cloudFieldSecretKey',
    endpoint: 'settings.cloudFieldEndpoint',
  },
  huawei: {
    access_key_id: 'settings.cloudFieldAccessKeyId',
    secret_access_key: 'settings.cloudFieldSecretAccessKey',
    endpoint: 'settings.cloudFieldEndpoint',
  },
  git: {
    repo_url: 'settings.cloudFieldRepoUrl',
    branch: 'settings.cloudFieldBranch',
    username: 'settings.cloudFieldUsernameOptional',
    token: 'settings.cloudFieldTokenOptional',
  },
}

const defaultRepoScanMaxDepth = 5
const minRepoScanMaxDepth = 1
const maxRepoScanMaxDepth = 20
const CLOUD_REMOTE_ROOT_DIR = 'skillflow'
function clampRepoScanMaxDepth(value: number) {
  if (!Number.isFinite(value) || value < minRepoScanMaxDepth) {
    return defaultRepoScanMaxDepth
  }
  if (value > maxRepoScanMaxDepth) {
    return maxRepoScanMaxDepth
  }
  return value
}

function getCloudProviderDisplayName(name: string, t: (key: TranslationKey) => string) {
  const key = CLOUD_PROVIDER_LABEL_KEYS[name]
  return key ? t(key) : name
}

function getCloudFieldLabel(providerName: string | undefined, fieldKey: string, fallback: string, t: (key: TranslationKey) => string) {
  const key = providerName ? CLOUD_FIELD_LABEL_KEYS[providerName]?.[fieldKey] : undefined
  return key ? t(key) : fallback
}

function splitCloudRemoteSegments(value: string | undefined) {
  return (value ?? '')
    .replace(/\\/g, '/')
    .split('/')
    .map(part => part.trim())
    .filter(part => part && part !== '.')
}

function getCloudRemotePathInputValue(storedRemotePath: string | undefined) {
  const parts = splitCloudRemoteSegments(storedRemotePath)
  if (parts[parts.length - 1] === CLOUD_REMOTE_ROOT_DIR) {
    return parts.slice(0, -1).join('/')
  }
  return parts.join('/')
}

function buildStoredCloudRemotePath(inputValue: string | undefined) {
  const parts = splitCloudRemoteSegments(inputValue)
  if (parts[parts.length - 1] !== CLOUD_REMOTE_ROOT_DIR) {
    parts.push(CLOUD_REMOTE_ROOT_DIR)
  }
  return `${parts.join('/')}/`
}

function buildCloudBackupPreviewPath(bucketName: string | undefined, storedRemotePath: string | undefined, bucketPlaceholder: string) {
  const bucket = (bucketName ?? '').trim() || bucketPlaceholder
  return `${bucket}/${buildStoredCloudRemotePath(getCloudRemotePathInputValue(storedRemotePath))}`
}

function buildEmptyCloudProfile() {
  return {
    bucketName: '',
    remotePath: buildStoredCloudRemotePath(''),
    credentials: {} as Record<string, string>,
  }
}

function getCloudProfileDraft(source: any, providerName: string) {
  const profile = source?.cloudProfiles?.[providerName] ?? buildEmptyCloudProfile()
  return {
    bucketName: profile.bucketName ?? '',
    remotePath: profile.remotePath ?? buildStoredCloudRemotePath(''),
    credentials: { ...(profile.credentials ?? {}) },
  }
}

function syncActiveCloudProfile(source: any) {
  const provider = source?.cloud?.provider
  if (!provider) {
    return source
  }
  return {
    ...source,
    cloudProfiles: {
      ...(source?.cloudProfiles ?? {}),
      [provider]: {
        bucketName: source?.cloud?.bucketName ?? '',
        remotePath: source?.cloud?.remotePath ?? buildStoredCloudRemotePath(''),
        credentials: { ...(source?.cloud?.credentials ?? {}) },
      },
    },
  }
}

function buildCloudFromProfile(source: any, providerName: string) {
  const profile = getCloudProfileDraft(source, providerName)
  return {
    ...source?.cloud,
    provider: providerName,
    bucketName: profile.bucketName,
    remotePath: profile.remotePath,
    credentials: profile.credentials,
  }
}

function ThemeOptionCard({ option, active, onSelect }: { option: ThemeOption; active: boolean; onSelect: (theme: Theme) => void }) {
  return (
    <button
      onClick={() => onSelect(option.id)}
      className="group relative overflow-hidden rounded-2xl p-2.5 text-left transition-all duration-300"
      style={{
        background: active ? 'var(--bg-elevated)' : 'var(--bg-surface)',
        border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
        boxShadow: active ? 'var(--shadow-card), var(--glow-accent-sm)' : 'var(--shadow-card)',
        transform: active ? 'translateY(-1px)' : 'none',
      }}
    >
      <div
        className="relative mb-2.5 h-24 overflow-hidden rounded-[18px]"
        style={{
          background: option.preview.shell,
          border: `1px solid ${option.preview.divider}`,
        }}
      >
        <div
          className="absolute inset-y-0 left-0"
          style={{
            width: '34%',
            background: option.preview.sidebar,
            borderRight: `1px solid ${option.preview.divider}`,
          }}
        />
        <div
          className="absolute left-3 top-3 h-6 rounded-xl"
          style={{
            width: 'calc(34% - 24px)',
            background: option.preview.sidebarSelection,
            boxShadow: `0 10px 22px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute right-4 top-4 h-4 rounded-full"
          style={{
            left: '40%',
            background: option.preview.search,
          }}
        />
        <div
          className="absolute right-10 top-11 h-9 rounded-2xl"
          style={{
            left: '40%',
            background: option.preview.panel,
            boxShadow: `0 14px 28px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute top-[53px] h-2 rounded-full"
          style={{
            left: '44%',
            width: '4rem',
            background: option.preview.text,
            opacity: 0.78,
          }}
        />
        <div
          className="absolute top-[66px] h-2 rounded-full"
          style={{
            left: '44%',
            width: '2.75rem',
            background: option.preview.textMuted,
            opacity: 0.55,
          }}
        />
        <div
          className="absolute bottom-4 right-4 h-9 w-9 rounded-2xl"
          style={{
            background: option.preview.accent,
            boxShadow: `0 12px 26px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute bottom-6 h-2 rounded-full"
          style={{
            left: '52%',
            width: '3rem',
            background: option.preview.textMuted,
            opacity: 0.4,
          }}
        />
      </div>

      <div className="flex items-start justify-between gap-2.5">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span
              className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
              style={{
                background: active ? 'var(--accent-glow)' : 'var(--bg-overlay)',
                color: active ? 'var(--accent-primary)' : 'var(--text-secondary)',
                border: '1px solid var(--border-base)',
              }}
            >
              {option.icon}
            </span>
            <div className="min-w-0">
              <p className="text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>{option.label}</p>
              <p className="text-[11px] uppercase tracking-[0.18em]" style={{ color: 'var(--text-muted)' }}>{option.tone}</p>
            </div>
          </div>
          <p
            className="mt-2 text-[11px] leading-4"
            style={{
              color: 'var(--text-secondary)',
              display: '-webkit-box',
              WebkitLineClamp: 2,
              WebkitBoxOrient: 'vertical',
              overflow: 'hidden',
              minHeight: '2rem',
            }}
          >
            {option.description}
          </p>
        </div>

        <span
          className="mt-0.5 flex h-6 w-6 items-center justify-center rounded-full"
          style={{
            background: active ? 'var(--accent-primary)' : 'transparent',
            color: active ? '#ffffff' : 'var(--text-disabled)',
            border: active ? 'none' : '1px solid var(--border-base)',
          }}
        >
          {active ? <Check size={14} /> : <div className="h-2.5 w-2.5 rounded-full" style={{ background: 'var(--bg-overlay)' }} />}
        </span>
      </div>
    </button>
  )
}

export default function SettingsPage() {
  const { theme, setTheme } = useThemeContext()
  const { t, lang, setLang } = useLanguage()
  const [tab, setTab] = useState<Tab>('agents')
  const [cfg, setCfg] = useState<any>(null)
  const [providers, setProviders] = useState<any[]>([])
  const [saving, setSaving] = useState(false)
  const [newScanDirs, setNewScanDirs] = useState<Record<string, string>>({})
  const [showAddCustomToolDialog, setShowAddCustomToolDialog] = useState(false)
  const [customAgentDraft, setCustomAgentDraft] = useState(createEmptyCustomAgentDraft())
  const [customAgentScanDirInput, setCustomAgentScanDirInput] = useState('')
  const [customAgentError, setCustomAgentError] = useState('')
  const [appVersion, setAppVersion] = useState('')
  const [appDataDir, setAppDataDir] = useState('')
  const [logDir, setLogDir] = useState('')
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [proxyTestURL, setProxyTestURL] = useState(DEFAULT_PROXY_TEST_URL)
  const [testingProxy, setTestingProxy] = useState(false)
  const cfgRef = useRef<any>(null)
  const savingRef = useRef(false)

  const themeOptions: ThemeOption[] = [
    {
      id: 'dark',
      label: 'Dark',
      tone: 'Ink Slate',
      description: t('settings.themeDark'),
      icon: <Moon size={15} />,
      preview: {
        shell: 'radial-gradient(circle at top right, rgba(154,168,193,0.12), transparent 28%), linear-gradient(180deg, #13171d 0%, #0f1318 100%)',
        sidebar: 'rgba(20, 24, 31, 0.94)',
        sidebarSelection: 'rgba(167, 183, 207, 0.12)',
        search: 'rgba(255,255,255,0.06)',
        panel: 'rgba(29, 35, 44, 0.94)',
        accent: '#a7b7cf',
        accentGlow: 'rgba(116, 132, 159, 0.22)',
        text: '#edf1f7',
        textMuted: '#7e8a9c',
        divider: 'rgba(255,255,255,0.07)',
      },
    },
    {
      id: 'young',
      label: 'Young',
      tone: 'Breeze Paper',
      description: t('settings.themeYoung'),
      icon: <Sparkles size={15} />,
      preview: {
        shell: 'radial-gradient(circle at top right, rgba(147,197,253,0.22), transparent 30%), radial-gradient(circle at bottom left, rgba(251,191,36,0.1), transparent 32%), linear-gradient(180deg, #f6faff 0%, #edf4fc 52%, #fffdf8 100%)',
        sidebar: 'rgba(230, 238, 248, 0.98)',
        sidebarSelection: 'rgba(76, 127, 198, 0.22)',
        search: 'rgba(67, 94, 131, 0.18)',
        panel: 'rgba(255, 255, 255, 0.99)',
        accent: '#4c7fc6',
        accentGlow: 'rgba(76, 127, 198, 0.22)',
        text: '#203854',
        textMuted: '#586f8a',
        divider: 'rgba(86, 111, 138, 0.18)',
      },
    },
    {
      id: 'light',
      label: 'Light',
      tone: 'Messor Calm',
      description: t('settings.themeLight'),
      icon: <Sun size={15} />,
      preview: {
        shell: 'linear-gradient(180deg, #f7f9fc 0%, #edf1f7 100%)',
        sidebar: 'rgba(231, 235, 242, 0.97)',
        sidebarSelection: 'rgba(20, 85, 217, 0.18)',
        search: 'rgba(54, 65, 82, 0.12)',
        panel: 'rgba(255, 255, 255, 0.99)',
        accent: '#1f5ce0',
        accentGlow: 'rgba(20, 85, 217, 0.22)',
        text: '#172434',
        textMuted: '#59687b',
        divider: 'rgba(15, 23, 42, 0.12)',
      },
    },
    {
      id: 'sport',
      label: 'Sport',
      tone: 'Field Pulse',
      description: t('settings.themeSport'),
      icon: <Activity size={15} />,
      preview: {
        shell: 'radial-gradient(circle at top right, rgba(105,246,184,0.24), transparent 30%), radial-gradient(circle at bottom left, rgba(0,220,253,0.1), transparent 34%), linear-gradient(180deg, #f4fff8 0%, #e8fff3 54%, #f9fffb 100%)',
        sidebar: 'rgba(229, 249, 239, 0.98)',
        sidebarSelection: 'rgba(0, 105, 71, 0.18)',
        search: 'rgba(36, 76, 64, 0.14)',
        panel: 'rgba(255, 255, 255, 0.99)',
        accent: '#006947',
        accentGlow: 'rgba(0, 105, 71, 0.2)',
        text: '#10392d',
        textMuted: '#47695e',
        divider: 'rgba(0, 105, 71, 0.14)',
      },
    },
  ]
  const settingsPathRows = buildSettingsPathRows(cfg, appDataDir)
  const appDataDirRow = settingsPathRows.find(row => row.key === 'appDataDir')
  const repoCacheDirRow = settingsPathRows.find(row => row.key === 'repoCacheDir')

  useEffect(() => {
    Promise.all([GetConfig(), ListCloudProviders(), shell.GetAppVersion(), shell.GetLogDir(), shell.GetAppDataDir()]).then(([c, p, v, logPath, dataPath]) => {
      setCfg(syncActiveCloudProfile(c))
      setProviders(orderCloudProviders(p ?? []))
      setAppVersion(v as string)
      setLogDir(logPath as string)
      setAppDataDir(dataPath as string)
    })
  }, [])

  useEffect(() => {
    cfgRef.current = cfg
    savingRef.current = saving
  }, [cfg, saving])

  const checkUpdate = async () => {
    setCheckingUpdate(true)
    try {
      const info = await CheckAppUpdateAndNotify()
      if (info.hasUpdate) {
        toast.success(t('settings.updateFound', { version: info.latestVersion }))
      } else {
        toast.info(t('settings.updateLatest', { version: info.currentVersion }))
      }
    } catch (e: any) {
      toast.error(t('settings.updateFailed', { msg: e?.message ?? String(e) }))
    } finally {
      setCheckingUpdate(false)
    }
  }

  const testProxyConnection = async () => {
    const payload = buildProxyConnectionPayload(proxyTestURL, cfg?.proxy)
    setTestingProxy(true)
    try {
      const result = await TestProxyConnection(payload.targetURL, payload.proxy)
      if (result.success) {
        toast.success(t('settings.proxyTestSuccess', {
          url: result.targetURL,
          status: String(result.statusCode),
          ms: String(result.elapsedMs),
        }))
      } else {
        toast.error(t('settings.proxyTestFailure', {
          url: result.targetURL,
          msg: result.message,
          ms: String(result.elapsedMs),
        }))
      }
    } catch (e: any) {
      toast.error(t('settings.proxyTestFailure', {
        url: payload.targetURL,
        msg: e?.message ?? String(e),
        ms: '0',
      }))
    } finally {
      setTestingProxy(false)
    }
  }

  const save = useCallback(async () => {
    const currentCfg = cfgRef.current
    if (!currentCfg || savingRef.current) return

    savingRef.current = true
    setSaving(true)
    try {
      const nextCfg = syncActiveCloudProfile({
        ...currentCfg,
      })
      await SaveConfig(nextCfg)
      setCfg(nextCfg)
    } finally {
      savingRef.current = false
      setSaving(false)
    }
  }, [])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      const key = event.key.toLowerCase()
      const isSaveShortcut = (event.ctrlKey || event.metaKey)
        && !event.altKey
        && !event.shiftKey
        && (event.code === 'KeyS' || key === 's')

      if (!isSaveShortcut || event.defaultPrevented || event.isComposing) {
        return
      }

      event.preventDefault()
      event.stopPropagation()
      void save()
    }

    document.addEventListener('keydown', handleKeyDown, true)
    return () => document.removeEventListener('keydown', handleKeyDown, true)
  }, [save])

  const updateActiveCloud = (patch: Record<string, any>) => {
    setCfg((prev: any) => syncActiveCloudProfile({
      ...prev,
      cloud: {
        ...prev.cloud,
        ...patch,
      },
    }))
  }

  const updateAgent = (name: string, field: string, value: any) => {
    setCfg((prev: any) => ({
      ...prev,
      agents: prev.agents.map((agent: any) => agent.name === name ? { ...agent, [field]: value } : agent)
    }))
  }

  const addScanDir = (name: string) => {
    const path = (newScanDirs[name] ?? '').trim()
    if (!path) return
    setCfg((prev: any) => ({
      ...prev,
      agents: prev.agents.map((agent: any) => {
        if (agent.name !== name) return agent
        const current = agent.scanDirs ?? []
        if (current.includes(path)) return agent
        return { ...agent, scanDirs: [...current, path] }
      })
    }))
    setNewScanDirs((prev) => ({ ...prev, [name]: '' }))
  }

  const updateScanDir = (name: string, index: number, value: string) => {
    setCfg((prev: any) => ({
      ...prev,
      agents: prev.agents.map((agent: any) => {
        if (agent.name !== name) return agent
        const next = [...(agent.scanDirs ?? [])]
        next[index] = value
        return { ...agent, scanDirs: next }
      })
    }))
  }

  const removeScanDir = (name: string, index: number) => {
    setCfg((prev: any) => ({
      ...prev,
      agents: prev.agents.map((agent: any) => {
        if (agent.name !== name) return agent
        return { ...agent, scanDirs: (agent.scanDirs ?? []).filter((_: string, i: number) => i !== index) }
      })
    }))
  }

  const setProxyMode = (mode: ProxyMode) => {
    setCfg((prev: any) => ({ ...prev, proxy: { ...prev.proxy, mode } }))
  }

  const setProxyURL = (url: string) => {
    setCfg((prev: any) => ({ ...prev, proxy: { ...prev.proxy, url } }))
  }

  const removeCustomAgentDraft = (name: string) => {
    setCfg((prev: any) => ({
      ...prev,
      agents: prev.agents.filter((agent: any) => !(agent.custom && agent.name === name)),
    }))
  }

  const pickDir = async (onPick: (path: string) => void, currentPath = '') => {
    const dir = await shell.OpenFolderDialog(currentPath)
    if (dir) onPick(dir)
  }

  const closeAddCustomToolDialog = () => {
    setShowAddCustomToolDialog(false)
    setCustomAgentError('')
    setCustomAgentScanDirInput('')
    setCustomAgentDraft(createEmptyCustomAgentDraft())
  }

  const addCustomAgentScanDir = () => {
    const path = customAgentScanDirInput.trim()
    if (!path) return
    setCustomAgentError('')
    setCustomAgentDraft(prev => {
      if (prev.scanDirs.includes(path)) {
        return prev
      }
      return { ...prev, scanDirs: [...prev.scanDirs, path] }
    })
    setCustomAgentScanDirInput('')
  }

  const updateCustomAgentScanDir = (index: number, value: string) => {
    setCustomAgentError('')
    setCustomAgentDraft(prev => {
      const next = [...prev.scanDirs]
      next[index] = value
      return { ...prev, scanDirs: next }
    })
  }

  const removeCustomAgentScanDir = (index: number) => {
    setCustomAgentError('')
    setCustomAgentDraft(prev => ({
      ...prev,
      scanDirs: prev.scanDirs.filter((_, currentIndex) => currentIndex !== index),
    }))
  }

  const saveCustomAgentDraft = () => {
    const validation = validateCustomAgentDraft(customAgentDraft, cfg?.agents ?? [])
    if (!validation.ok) {
      setCustomAgentError(
        validation.reason === 'duplicate_name'
          ? t('settings.agentNameDuplicate')
          : t('settings.agentFieldsRequired'),
      )
      return
    }

    setCfg((prev: any) => ({
      ...prev,
      agents: [...(prev.agents ?? []), buildCustomAgentProfile(customAgentDraft)],
    }))
    closeAddCustomToolDialog()
  }

  const selectedProvider = providers.find((p: any) => p.name === cfg?.cloud?.provider)
  const proxyMode: ProxyMode = (cfg?.proxy?.mode as ProxyMode) || 'none'
  const cloudRemotePathInput = getCloudRemotePathInputValue(cfg?.cloud?.remotePath)
  const cloudBackupPreviewPath = buildCloudBackupPreviewPath(cfg?.cloud?.bucketName, cfg?.cloud?.remotePath, t('settings.remotePathBucketPlaceholder'))
  if (!cfg) return <div className="p-8" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>

  return (
    <div className="min-h-full w-full max-w-6xl p-6 md:p-8">
      <div className="mb-6 flex flex-col gap-3 xl:flex-row xl:items-center xl:justify-between">
        <h2 className="text-lg font-semibold flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
          <Settings size={18} /> {t('settings.title')}
        </h2>
        <div className="flex flex-wrap items-center gap-3 xl:justify-end">
          {appVersion && (
            <span className="text-xs font-mono" style={{ color: 'var(--text-muted)' }}>
              {appVersion === 'dev' ? 'dev' : appVersion.startsWith('v') ? appVersion : `v${appVersion}`}
            </span>
          )}
          <GlassButton
            size="md"
            icon={<RefreshCw className={checkingUpdate ? 'animate-spin' : ''} />}
            iconPosition="start"
            onClick={checkUpdate}
            disabled={checkingUpdate}
          >
            {checkingUpdate ? t('settings.checkingUpdate') : t('settings.checkUpdate')}
          </GlassButton>
        </div>
      </div>

      {/* Tabs */}
      <GlassTabs
        aria-label={t('settings.title')}
        className="mb-6 max-w-full"
        value={tab}
        onValueChange={value => setTab(value)}
        highlightClassName="bg-[var(--bg-elevated)]"
        options={(['agents', 'cloud', 'network', 'general'] as Tab[]).map(tabKey => {
          const labels: Record<Tab, string> = {
            agents: t('settings.tabTools'),
            cloud: t('settings.tabCloud'),
            general: t('settings.tabGeneral'),
            network: t('settings.tabNetwork'),
          }
          return { value: tabKey, label: labels[tabKey] }
        })}
      />

      {/* Agents tab */}
      {tab === 'agents' && (
        <div className="space-y-4">
          {(cfg.agents ?? []).map((agent: any) => (
            <div
              key={agent.name}
              className="rounded-xl p-4"
              style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}
            >
              <div className="flex items-center justify-between mb-3">
                <div className="flex items-center gap-2.5">
                  <ToolIcon name={agent.name} size={28} />
                  <span className="font-medium text-sm" style={{ color: 'var(--text-primary)' }}>{agent.name}</span>
                </div>
                <Checkbox
                  size="sm"
                  label={t('settings.toolEnabled')}
                  checked={!!agent.enabled}
                  onChange={checked => updateAgent(agent.name, 'enabled', checked)}
                />
              </div>

              <div className="space-y-3">
                <section
                  className="rounded-xl p-3"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <p className="mb-3 text-xs font-semibold uppercase tracking-[0.16em]" style={{ color: 'var(--text-muted)' }}>
                    {t('settings.skillPathsSection')}
                  </p>

                  <div className="mb-3">
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.pushPath')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.pushDir ?? ''}
                        onChange={e => updateAgent(agent.name, 'pushDir', e.target.value)}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'pushDir', dir), agent.pushDir ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                    </div>
                  </div>

                  <div>
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.scanPaths')}</p>
                    <div className="space-y-2">
                      {(agent.scanDirs ?? []).map((dir: string, idx: number) => (
                        <div key={`${agent.name}-scan-${idx}`} className="flex gap-2">
                          <input
                            value={dir}
                            onChange={e => updateScanDir(agent.name, idx, e.target.value)}
                            className="input-base flex-1 font-mono"
                          />
                          <button
                            onClick={() => pickDir(d => updateScanDir(agent.name, idx, d), dir ?? '')}
                            className="btn-secondary px-2.5 rounded-lg"
                            title={t('settings.selectDir')}
                          >
                            <FolderOpen size={14} />
                          </button>
                          <button
                            onClick={() => removeScanDir(agent.name, idx)}
                            className="btn-secondary px-2.5 rounded-lg"
                            title={t('settings.deleteScanPath')}
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      ))}
                    </div>
                    <div className="mt-2 flex gap-2">
                      <input
                        value={newScanDirs[agent.name] ?? ''}
                        onChange={e => setNewScanDirs(prev => ({ ...prev, [agent.name]: e.target.value }))}
                        placeholder="/path/to/scan"
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(d => setNewScanDirs(prev => ({ ...prev, [agent.name]: d })), newScanDirs[agent.name] ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                      <button
                        onClick={() => addScanDir(agent.name)}
                        className="btn-secondary px-3 py-1.5 rounded-lg text-sm flex items-center gap-1"
                      >
                        <Plus size={14} /> {t('settings.addPath')}
                      </button>
                    </div>
                  </div>
                </section>

                <section
                  className="rounded-xl p-3"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <p className="mb-3 text-xs font-semibold uppercase tracking-[0.16em]" style={{ color: 'var(--text-muted)' }}>
                    {t('settings.memoryPathsSection')}
                  </p>

                  <div className="mb-3">
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.agentMemoryPath')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.memoryPath ?? ''}
                        onChange={e => updateAgent(agent.name, 'memoryPath', e.target.value)}
                        placeholder={t('settings.agentMemoryPathPlaceholder')}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'memoryPath', dir), agent.memoryPath ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                    </div>
                  </div>

                  <div>
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.agentRulesDir')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.rulesDir ?? ''}
                        onChange={e => updateAgent(agent.name, 'rulesDir', e.target.value)}
                        placeholder={t('settings.agentRulesDirPlaceholder')}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'rulesDir', dir), agent.rulesDir ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                    </div>
                  </div>

                  <div className="mt-3">
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.agentAgentsDir')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.agentsDir ?? ''}
                        onChange={e => updateAgent(agent.name, 'agentsDir', e.target.value)}
                        placeholder={t('settings.agentAgentsDirPlaceholder')}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'agentsDir', dir), agent.agentsDir ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                    </div>
                  </div>

                  <div className="mt-3">
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.agentMcpConfigPath')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.mcpConfigPath ?? ''}
                        onChange={e => updateAgent(agent.name, 'mcpConfigPath', e.target.value)}
                        placeholder={t('settings.agentMcpConfigPathPlaceholder')}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'mcpConfigPath', dir), agent.mcpConfigPath ?? '')}
                        className="btn-secondary px-2.5 rounded-lg"
                        title={t('settings.selectDir')}
                      >
                        <FolderOpen size={14} />
                      </button>
                    </div>
                  </div>
                </section>
              </div>

              {agent.custom && (
                <button
                  onClick={() => removeCustomAgentDraft(agent.name)}
                  className="mt-2 text-xs flex items-center gap-1 transition-colors"
                  style={{ color: 'var(--color-error)' }}
                >
                  <Trash2 size={12} /> {t('settings.deleteTool')}
                </button>
              )}
            </div>
          ))}

          {/* Add custom agent */}
          <div
            className="rounded-xl p-4"
            style={{ border: '1px dashed var(--border-surface)', background: 'var(--bg-surface)' }}
          >
            <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
              <div>
                <p className="text-sm" style={{ color: 'var(--text-primary)' }}>{t('settings.addCustomTool')}</p>
                <p className="mt-1 text-xs leading-5" style={{ color: 'var(--text-muted)' }}>
                  {t('settings.addCustomToolDialogHint')}
                </p>
              </div>
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                icon={<Plus />}
                iconPosition="start"
                onClick={() => {
                  setCustomAgentError('')
                  setCustomAgentScanDirInput('')
                  setCustomAgentDraft(createEmptyCustomAgentDraft())
                  setShowAddCustomToolDialog(true)
                }}
              >
                {t('settings.addCustomTool')}
              </GlassButton>
            </div>
          </div>

          <GlassDialog
            open={showAddCustomToolDialog}
            onOpenChange={(next, details) => {
              if (next) return
              // The pane is fully controlled by the parent: Save keeps it open until
              // validation passes (success closes it, failure shows the error below).
              if (details.reason === 'close-press') {
                details.cancel()
                return
              }
              closeAddCustomToolDialog()
            }}
          >
            <GlassDialogContent className="w-[min(35rem,calc(100%-2rem))]">
              <GlassDialogIcon>
                <Plus style={{ color: 'var(--accent-primary)' }} />
              </GlassDialogIcon>
              <GlassDialogTitle>{t('settings.addCustomToolDialogTitle')}</GlassDialogTitle>
              <GlassDialogDescription>{t('settings.addCustomToolDialogHint')}</GlassDialogDescription>
              <div className="min-h-0 flex-1 space-y-4 overflow-y-auto pr-1">
                <div>
                  <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.toolName')}</p>
                  <GlassInput
                    size="lg"
                    value={customAgentDraft.name}
                    onValueChange={value => {
                      setCustomAgentError('')
                      setCustomAgentDraft(prev => ({ ...prev, name: value }))
                    }}
                    placeholder={t('settings.toolName')}
                    clearLabel={t('common.clear')}
                    className="w-full"
                  />
                </div>

                <section
                  className="rounded-xl p-3"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <p className="mb-3 text-xs font-semibold uppercase tracking-[0.16em]" style={{ color: 'var(--text-muted)' }}>
                    {t('settings.skillPathsSection')}
                  </p>
                  <div>
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.addCustomToolSkillPath')}</p>
                    <div className="flex gap-2">
                      <GlassInput
                        size="md"
                        value={customAgentDraft.pushDir}
                        onValueChange={value => {
                          setCustomAgentError('')
                          setCustomAgentDraft(prev => ({ ...prev, pushDir: value }))
                        }}
                        placeholder="/path/to/push"
                        clearLabel={t('common.clear')}
                        className="min-w-0 flex-1 w-auto"
                        inputClassName="font-mono"
                      />
                      <GlassButton
                        size="md"
                        material="tinted"
                        className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                        aria-label={t('settings.selectDir')}
                        title={t('settings.selectDir')}
                        icon={<FolderOpen />}
                        onClick={() => pickDir(dir => setCustomAgentDraft(prev => ({ ...prev, pushDir: dir })), customAgentDraft.pushDir)}
                      />
                    </div>
                    <p className="mt-2 text-xs leading-5" style={{ color: 'var(--text-muted)' }}>
                      {t('settings.customToolScanPathHint')}
                    </p>
                  </div>

                  <div className="mt-3">
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.scanPaths')}</p>
                    <div className="space-y-2">
                      {customAgentDraft.scanDirs.map((dir, index) => (
                        <div key={`custom-agent-scan-${index}`} className="flex gap-2">
                          <GlassInput
                            size="md"
                            value={dir}
                            onValueChange={value => updateCustomAgentScanDir(index, value)}
                            placeholder="/path/to/scan"
                            clearLabel={t('common.clear')}
                            className="min-w-0 flex-1 w-auto"
                            inputClassName="font-mono"
                          />
                          <GlassButton
                            size="md"
                            material="tinted"
                            className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                            aria-label={t('settings.selectDir')}
                            title={t('settings.selectDir')}
                            icon={<FolderOpen />}
                            onClick={() => pickDir(path => updateCustomAgentScanDir(index, path), dir)}
                          />
                          <GlassButton
                            size="md"
                            material="tinted"
                            className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                            aria-label={t('settings.deleteScanPath')}
                            title={t('settings.deleteScanPath')}
                            icon={<Trash2 />}
                            onClick={() => removeCustomAgentScanDir(index)}
                          />
                        </div>
                      ))}
                    </div>
                    <div className="mt-2 flex gap-2">
                      <GlassInput
                        size="md"
                        value={customAgentScanDirInput}
                        onValueChange={value => {
                          setCustomAgentError('')
                          setCustomAgentScanDirInput(value)
                        }}
                        placeholder="/path/to/scan"
                        clearLabel={t('common.clear')}
                        className="min-w-0 flex-1 w-auto"
                        inputClassName="font-mono"
                      />
                      <GlassButton
                        size="md"
                        material="tinted"
                        className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                        aria-label={t('settings.selectDir')}
                        title={t('settings.selectDir')}
                        icon={<FolderOpen />}
                        onClick={() => pickDir(setCustomAgentScanDirInput, customAgentScanDirInput)}
                      />
                      <GlassButton
                        size="md"
                        material="tinted"
                        className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                        icon={<Plus />}
                        iconPosition="start"
                        onClick={addCustomAgentScanDir}
                      >
                        {t('settings.addPath')}
                      </GlassButton>
                    </div>
                  </div>
                </section>

                <section
                  className="rounded-xl p-3"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <p className="mb-3 text-xs font-semibold uppercase tracking-[0.16em]" style={{ color: 'var(--text-muted)' }}>
                    {t('settings.memoryPathsSection')}
                  </p>

                  <div className="mb-3">
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.agentMemoryPath')}</p>
                    <GlassInput
                      size="md"
                      value={customAgentDraft.memoryPath}
                      onValueChange={value => {
                        setCustomAgentError('')
                        setCustomAgentDraft(prev => ({ ...prev, memoryPath: value }))
                      }}
                      placeholder={t('settings.agentMemoryPathPlaceholder')}
                      clearLabel={t('common.clear')}
                      className="w-full"
                      inputClassName="font-mono"
                    />
                  </div>

                  <div>
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.agentRulesDir')}</p>
                    <div className="flex gap-2">
                      <GlassInput
                        size="md"
                        value={customAgentDraft.rulesDir}
                        onValueChange={value => {
                          setCustomAgentError('')
                          setCustomAgentDraft(prev => ({ ...prev, rulesDir: value }))
                        }}
                        placeholder={t('settings.agentRulesDirPlaceholder')}
                        clearLabel={t('common.clear')}
                        className="min-w-0 flex-1 w-auto"
                        inputClassName="font-mono"
                      />
                      <GlassButton
                        size="md"
                        material="tinted"
                        className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                        aria-label={t('settings.selectDir')}
                        title={t('settings.selectDir')}
                        icon={<FolderOpen />}
                        onClick={() => pickDir(dir => setCustomAgentDraft(prev => ({ ...prev, rulesDir: dir })), customAgentDraft.rulesDir)}
                      />
                    </div>
                  </div>

                  <div className="mt-3">
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.agentAgentsDir')}</p>
                    <div className="flex gap-2">
                      <GlassInput
                        size="md"
                        value={customAgentDraft.agentsDir}
                        onValueChange={value => {
                          setCustomAgentError('')
                          setCustomAgentDraft(prev => ({ ...prev, agentsDir: value }))
                        }}
                        placeholder={t('settings.agentAgentsDirPlaceholder')}
                        clearLabel={t('common.clear')}
                        className="min-w-0 flex-1 w-auto"
                        inputClassName="font-mono"
                      />
                      <GlassButton
                        size="md"
                        material="tinted"
                        className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                        aria-label={t('settings.selectDir')}
                        title={t('settings.selectDir')}
                        icon={<FolderOpen />}
                        onClick={() => pickDir(dir => setCustomAgentDraft(prev => ({ ...prev, agentsDir: dir })), customAgentDraft.agentsDir)}
                      />
                    </div>
                  </div>

                  <div className="mt-3">
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.agentMcpConfigPath')}</p>
                    <GlassInput
                      size="md"
                      value={customAgentDraft.mcpConfigPath}
                      onValueChange={value => {
                        setCustomAgentError('')
                        setCustomAgentDraft(prev => ({ ...prev, mcpConfigPath: value }))
                      }}
                      placeholder={t('settings.agentMcpConfigPathPlaceholder')}
                      clearLabel={t('common.clear')}
                      className="w-full"
                      inputClassName="font-mono"
                    />
                  </div>
                </section>
              </div>

              {customAgentError && (
                <div
                  className="rounded-lg px-3 py-2 text-sm"
                  style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}
                >
                  {customAgentError}
                </div>
              )}

              <GlassDialogFooter>
                <GlassDialogClose onClick={closeAddCustomToolDialog}>{t('common.cancel')}</GlassDialogClose>
                <GlassDialogClose variant="solid" onClick={saveCustomAgentDraft}>{t('settings.addCustomToolSave')}</GlassDialogClose>
              </GlassDialogFooter>
            </GlassDialogContent>
          </GlassDialog>
        </div>
      )}

      {/* Cloud tab */}
      {tab === 'cloud' && (
        <div className="space-y-4">
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.cloudProvider')}</p>
            <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
              {providers.map((p: any) => (
                <button
                  key={p.name}
                  onClick={() => setCfg((prev: any) => {
                    const synced = syncActiveCloudProfile(prev)
                    return {
                      ...synced,
                      cloud: buildCloudFromProfile(synced, p.name),
                    }
                  })}
                  className="flex min-h-[84px] items-center justify-center rounded-xl px-4 py-3 text-center text-sm leading-snug transition-all duration-200 whitespace-normal"
                  style={cfg.cloud?.provider === p.name ? {
                    background: 'var(--accent-glow)',
                    color: 'var(--accent-primary)',
                    border: '1px solid var(--border-accent)',
                    boxShadow: 'var(--glow-accent-sm)',
                  } : {
                    background: 'var(--bg-elevated)',
                    color: 'var(--text-secondary)',
                    border: '1px solid var(--border-base)',
                  }}
                >
                  {getCloudProviderDisplayName(p.name, t)}
                </button>
              ))}
            </div>
          </div>

          {selectedProvider && (
            <>
              {cfg.cloud?.provider !== 'git' && (
                <>
                  <div>
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.bucket')}</p>
                    <GlassInput
                      size="md"
                      value={cfg.cloud?.bucketName ?? ''}
                      onValueChange={value => updateActiveCloud({ bucketName: value })}
                      clearLabel={t('common.clear')}
                      className="w-full"
                    />
                  </div>

                  <div>
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.remotePath')}</p>
                    <GlassInput
                      size="md"
                      value={cloudRemotePathInput}
                      onValueChange={value => updateActiveCloud({ remotePath: buildStoredCloudRemotePath(value) })}
                      placeholder="team-a/nightly"
                      clearLabel={t('common.clear')}
                      className="w-full"
                      inputClassName="font-mono"
                    />
                    <p className="mt-2 text-xs leading-5" style={{ color: 'var(--text-muted)' }}>
                      {t('settings.remotePathHint')}
                    </p>
                  </div>

                  <div
                    className="relative overflow-hidden rounded-2xl px-4 py-3"
                    style={{
                      background: 'linear-gradient(135deg, color-mix(in srgb, var(--accent-glow) 58%, transparent) 0%, color-mix(in srgb, var(--bg-elevated) 92%, transparent) 100%)',
                      border: '1px solid color-mix(in srgb, var(--border-accent) 68%, var(--border-base) 32%)',
                      boxShadow: 'var(--shadow-card)',
                    }}
                  >
                    <div
                      className="pointer-events-none absolute inset-y-0 right-0 w-28"
                      style={{
                        background: 'radial-gradient(circle at top right, color-mix(in srgb, var(--accent-primary) 28%, transparent) 0%, transparent 72%)',
                        opacity: 0.8,
                      }}
                    />
                    <p className="text-xs uppercase tracking-[0.18em]" style={{ color: 'var(--text-muted)' }}>
                      {t('settings.remotePathPreview')}
                    </p>
                    <p className="mt-2 text-sm font-mono break-all" style={{ color: 'var(--text-primary)' }}>
                      {cloudBackupPreviewPath}
                    </p>
                  </div>
                </>
              )}
              {selectedProvider.fields.map((f: any) => (
                <div key={f.key}>
                  <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{getCloudFieldLabel(cfg.cloud?.provider, f.key, f.label, t)}</p>
                  <GlassInput
                    size="md"
                    type={f.secret ? 'password' : 'text'}
                    placeholder={f.placeholder ?? ''}
                    value={cfg.cloud?.credentials?.[f.key] ?? ''}
                    onValueChange={value => updateActiveCloud({
                      credentials: { ...(cfg.cloud?.credentials ?? {}), [f.key]: value },
                    })}
                    clearLabel={t('common.clear')}
                    className="w-full"
                    inputClassName="font-mono"
                  />
                </div>
              ))}
              <div>
                <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.syncInterval')}</p>
                <GlassInput
                  size="md"
                  type="number"
                  min={0}
                  value={String(cfg.cloud?.syncIntervalMinutes ?? 0)}
                  onValueChange={value => updateActiveCloud({ syncIntervalMinutes: parseInt(value) || 0 })}
                  clearLabel={t('common.clear')}
                  className="w-32"
                />
              </div>
              <Checkbox
                label={t('settings.enableAutoBackup')}
                checked={!!cfg.cloud?.enabled}
                onChange={checked => updateActiveCloud({ enabled: checked })}
              />
            </>
          )}
        </div>
      )}

      {/* General tab */}
      {tab === 'general' && (
        <div className="space-y-4">
          {isWeb && <WebAccessSection />}
          {/* Language */}
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.language')}</p>
            <GlassTabs
              aria-label={t('settings.language')}
              value={lang}
              onValueChange={value => setLang(value)}
              highlightClassName="bg-[var(--bg-elevated)]"
              options={[
                { value: 'zh', label: '中文' },
                { value: 'en', label: 'English' },
              ]}
            />
          </div>

          {/* Theme */}
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.theme')}</p>
            <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
              {themeOptions.map((option) => (
                <ThemeOptionCard
                  key={option.id}
                  option={option}
                  active={theme === option.id}
                  onSelect={setTheme}
                />
              ))}
            </div>
            <p className="mt-2 text-xs leading-5" style={{ color: 'var(--text-muted)' }}>
              {t('settings.themeHint')}
            </p>
          </div>

          {/* Skill install mode (issue #104): strict global setting, shared config.json */}
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.skillInstallMode')}</p>
            <GlassTabs
              aria-label={t('settings.skillInstallMode')}
              className="mb-2"
              value={normalizeSkillInstallMode(cfg.skillInstallMode)}
              onValueChange={value => setCfg((p: any) => ({ ...p, skillInstallMode: normalizeSkillInstallMode(value) }))}
              highlightClassName="bg-[var(--bg-elevated)]"
              options={[
                { value: 'symlink', label: t('settings.skillInstallModeSymlink') },
                { value: 'copy', label: t('settings.skillInstallModeCopy') },
              ]}
            />
            <p className="text-xs leading-5" style={{ color: 'var(--text-muted)' }}>{t('settings.skillInstallModeHint')}</p>
          </div>

          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.logLevel')}</p>
            <GlassTabs
              aria-label={t('settings.logLevel')}
              className="mb-2"
              value={cfg.logLevel ?? 'error'}
              onValueChange={value => setCfg((p: any) => ({ ...p, logLevel: value }))}
              highlightClassName="bg-[var(--bg-elevated)]"
              options={[
                { value: 'debug', label: 'Debug' },
                { value: 'info', label: 'Info' },
                { value: 'error', label: 'Error' },
              ]}
            />
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.logLevelHint')}</p>
          </div>
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.launchAtLogin')}</p>
            {isWeb ? (
              <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('settings.launchAtLoginWebHint')}</p>
            ) : (
              <Checkbox
                label={t('settings.launchAtLoginHint')}
                checked={!!cfg.launchAtLogin}
                onChange={checked => setCfg((p: any) => ({ ...p, launchAtLogin: checked }))}
              />
            )}
          </div>
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.logDir')}</p>
            <div className="flex items-center gap-2">
              <GlassButton size="md" onClick={() => shell.OpenLogDir()}>
                {t('settings.openLogDir')}
              </GlassButton>
              <span className="text-xs font-mono break-all" style={{ color: 'var(--text-muted)' }}>{logDir}</span>
            </div>
            <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.logDirHint')}</p>
          </div>
          {appDataDirRow && (
            <div>
              <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.appDataDir')}</p>
              <div className="flex items-center gap-2">
                <GlassButton size="md" onClick={() => shell.OpenAppDataDir()}>
                  {t('settings.openAppDataDir')}
                </GlassButton>
                <span className="text-xs font-mono break-all" style={{ color: 'var(--text-muted)' }}>{appDataDirRow.value}</span>
              </div>
              <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.appDataDirHint')}</p>
            </div>
          )}
          {repoCacheDirRow && (
            <div>
              <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.repoCacheDir')}</p>
              <div className="flex gap-2">
                <GlassInput
                  size="md"
                  value={repoCacheDirRow.value}
                  onValueChange={value => setCfg((p: any) => ({ ...p, repoCacheDir: value }))}
                  clearLabel={t('common.clear')}
                  className="min-w-0 flex-1 w-auto"
                  inputClassName="font-mono"
                />
                <GlassButton
                  size="md"
                  className="w-10 !px-0"
                  aria-label={t('settings.selectDir')}
                  title={t('settings.selectDir')}
                  icon={<FolderOpen />}
                  onClick={() => pickDir(d => setCfg((p: any) => ({ ...p, repoCacheDir: d })), repoCacheDirRow.value)}
                />
              </div>
              <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.repoCacheDirHint')}</p>
            </div>
          )}
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.repoScanMaxDepth')}</p>
            <GlassInput
              size="md"
              type="number"
              min={minRepoScanMaxDepth}
              max={maxRepoScanMaxDepth}
              value={String(cfg.repoScanMaxDepth ?? defaultRepoScanMaxDepth)}
              onValueChange={value => setCfg((p: any) => ({
                ...p,
                repoScanMaxDepth: clampRepoScanMaxDepth(parseInt(value, 10)),
              }))}
              clearLabel={t('common.clear')}
              className="w-32"
            />
            <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.repoScanMaxDepthHint')}</p>
          </div>
          <div>
            <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.defaultCategory')}</p>
            <div
              className="rounded-lg px-3 py-2 text-sm"
              style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-secondary)' }}
            >
              {t('settings.defaultCategoryValue')}
            </div>
            <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.defaultCategoryHint')}</p>
          </div>
        </div>
      )}

      {/* Network tab */}
      {tab === 'network' && (
        <div className="space-y-6">
          <div>
            <p className="text-sm mb-1 flex items-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
              <Globe size={14} /> {t('settings.proxy')}
            </p>
            <p className="text-xs mb-4" style={{ color: 'var(--text-muted)' }}>
              {t('settings.proxyHint')}
            </p>

            <div className="space-y-2">
              {([
                ['none',   t('settings.proxyNone'),   t('settings.proxyNoneDesc')],
                ['system', t('settings.proxySystem'), t('settings.proxySystemDesc')],
                ['manual', t('settings.proxyManual'), t('settings.proxyManualDesc')],
              ] as [ProxyMode, string, string][]).map(([mode, label, desc]) => (
                <div
                  key={mode}
                  onClick={() => setProxyMode(mode)}
                  className="flex items-start gap-3 p-3 rounded-xl cursor-pointer transition-all duration-200 select-none"
                  style={proxyMode === mode ? {
                    background: 'var(--accent-glow)',
                    border: '1px solid var(--border-accent)',
                  } : {
                    background: 'var(--bg-elevated)',
                    border: '1px solid var(--border-base)',
                  }}
                >
                  <div
                    className="mt-0.5 w-4 h-4 rounded-full border-2 flex items-center justify-center shrink-0 transition-all duration-200"
                    style={proxyMode === mode ? {
                      borderColor: 'var(--accent-secondary)',
                      background: 'var(--accent-secondary)',
                    } : {
                      borderColor: 'var(--text-muted)',
                    }}
                  >
                    {proxyMode === mode && <div className="w-1.5 h-1.5 bg-white rounded-full" />}
                  </div>
                  <div>
                    <p className="text-sm font-medium leading-snug" style={{ color: 'var(--text-primary)' }}>{label}</p>
                    <p className="text-xs mt-0.5" style={{ color: 'var(--text-muted)' }}>{desc}</p>
                  </div>
                </div>
              ))}
            </div>
          </div>

          {proxyMode === 'manual' && (
            <div>
              <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.proxyUrl')}</p>
              <GlassInput
                size="md"
                value={cfg.proxy?.url ?? ''}
                onValueChange={value => setProxyURL(value)}
                placeholder="http://127.0.0.1:7890"
                clearLabel={t('common.clear')}
                className="w-full"
                inputClassName="font-mono"
              />
              <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>
                {t('settings.proxyUrlHint')}
              </p>
            </div>
          )}

          <div
            className="rounded-xl p-4 space-y-3"
            style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}
          >
            <div>
              <p className="text-sm mb-1" style={{ color: 'var(--text-primary)' }}>{t('settings.proxyTestTitle')}</p>
              <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('settings.proxyTestHint')}</p>
            </div>
            <div>
              <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.proxyTestUrl')}</p>
              <GlassInput
                size="md"
                value={proxyTestURL}
                onValueChange={value => setProxyTestURL(value)}
                placeholder={DEFAULT_PROXY_TEST_URL}
                clearLabel={t('common.clear')}
                className="w-full"
                inputClassName="font-mono"
              />
              <p className="mt-1.5 text-xs" style={{ color: 'var(--text-muted)' }}>
                {t('settings.proxyTestUrlHint')}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                icon={<RefreshCw className={testingProxy ? 'animate-spin' : ''} />}
                iconPosition="start"
                onClick={testProxyConnection}
                disabled={testingProxy || !cfg}
              >
                {testingProxy ? t('settings.proxyTesting') : t('settings.proxyTestAction')}
              </GlassButton>
            </div>
          </div>
        </div>
      )}

      <GlassButton
        size="md"
        material="tinted"
        className="mt-8 bg-[var(--btn-primary-bg)] text-white"
        onClick={save}
        disabled={saving}
      >
        {saving ? t('common.saving') : t('settings.saveSettings')}
      </GlassButton>
    </div>
  )
}

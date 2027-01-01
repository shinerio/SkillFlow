import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router-dom'
import { isWeb, shell } from '../lib/shell'
import { backendClient } from '../lib/backendClient'
import { Plus, Trash2, Settings, Globe, FolderOpen, RefreshCw, Cpu, Flame, Radar, Compass, Check, Server, Eye, EyeOff } from 'lucide-react'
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
import {
  GetConfig,
  SaveConfig,
  ListCloudProviders,
  CheckAppUpdateAndNotify,
  TestProxyConnection,
  GetVaultStatus,
  GetPersonaPlatformRoots,
  SavePersonaPlatformRoots,
  AdoptPersona,
  ListRemoteHosts,
  ConnectRemoteHost,
  SetRemoteHostHidden,
  type VaultStatus,
  type PersonaPlatform,
  type PersonaPlatformRoots,
} from '../lib/backend'
import type { RemoteHostSummary } from '../lib/remoteHosts'
import RemoteHostDialog from '../components/RemoteHostDialog'
import { VaultDialog, VaultStatusBar, type VaultDialogMode } from '../components/VaultDialog'
import { resolveVaultPromptMode } from '../lib/vaultErrors'

type WebAccessInfo = { source: string; configured: boolean; loopbackOnly: boolean; tls: boolean }

function WebAccessSection({ onGoCloudSettings }: { onGoCloudSettings: () => void }) {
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

  const isMaster = info?.source === 'master'
  const managed = info?.source === 'env' || info?.source === 'environment' || info?.source === 'file'
  const normalizedSource = info?.source === 'environment' ? 'env' : (info?.source || 'none')
  const sourceKey = `web.access.source.${normalizedSource}` as TranslationKey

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
      {isMaster ? (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('web.access.masterManaged')}</p>
          <GlassButton size="sm" onClick={onGoCloudSettings}>
            {t('personas.goToVaultSettings')}
          </GlassButton>
        </div>
      ) : !managed && (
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

function RemoteHostsSettingsCard() {
  const { t } = useLanguage()
  const [hosts, setHosts] = useState<RemoteHostSummary[]>([])
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [connectingId, setConnectingId] = useState<string | null>(null)
  const [togglingHiddenId, setTogglingHiddenId] = useState<string | null>(null)
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('init')
  const [pendingConnectHostId, setPendingConnectHostId] = useState<string | null>(null)

  const load = useCallback(() => {
    ListRemoteHosts().then(list => setHosts(list ?? [])).catch(() => {})
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const handleConnect = async (id: string) => {
    setConnectingId(id)
    try {
      const updated = await ConnectRemoteHost(id)
      toast.success(t('remoteHosts.connected', { name: updated.name }))
      load()
    } catch (e: any) {
      const promptMode = resolveVaultPromptMode(e)
      if (promptMode) {
        setPendingConnectHostId(id)
        setVaultDialogMode(promptMode)
        setVaultDialogOpen(true)
      } else {
        toast.error(String(e?.message ?? e ?? ''))
      }
      load()
    } finally {
      setConnectingId(null)
    }
  }

  const handleToggleHidden = async (host: RemoteHostSummary) => {
    setTogglingHiddenId(host.id)
    try {
      await SetRemoteHostHidden(host.id, !host.hidden)
      load()
    } catch (e: any) {
      toast.error(String(e?.message ?? e ?? ''))
    } finally {
      setTogglingHiddenId(null)
    }
  }

  return (
    <div className="rounded-xl p-4 space-y-3" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Server size={18} style={{ color: 'var(--accent-primary)' }} />
          <div>
            <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('remoteHosts.title')}</p>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.desc')}</p>
          </div>
        </div>
        <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => { setEditingId(null); setDialogOpen(true) }}>
          <Plus size={14} className="mr-1" />
          {t('remoteHosts.addHost')}
        </GlassButton>
      </div>
      {hosts.length === 0 ? (
        <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.emptyHosts')}</p>
      ) : (
        <div className="space-y-2">
          {hosts.map(h => (
            <div
              key={h.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg px-3 py-2"
              style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)', opacity: h.hidden ? 0.65 : 1 }}
            >
              <div className="min-w-0 flex items-center gap-2">
                <span
                  className="w-2 h-2 rounded-full shrink-0"
                  style={{ background: h.state === 'connected' ? 'var(--color-success)' : 'var(--text-disabled)' }}
                />
                <span className="text-sm font-medium truncate" style={{ color: 'var(--text-primary)' }}>{h.name}</span>
                <span className="text-xs font-mono truncate" style={{ color: 'var(--text-muted)' }}>{h.endpointLabel}</span>
                <span className="text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-hover)', color: 'var(--text-secondary)' }}>
                  {h.enabledAgentCount} agents
                </span>
                {h.hidden && (
                  <span className="text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-hover)', color: 'var(--text-muted)' }}>
                    {t('remoteHosts.hiddenBadge')}
                  </span>
                )}
              </div>
              <div className="flex items-center gap-1.5">
                {!h.hidden && h.state !== 'connected' && (
                  <GlassButton size="sm" disabled={connectingId === h.id} onClick={() => void handleConnect(h.id)}>
                    {connectingId === h.id ? t('common.loading') : t('remoteHosts.connect')}
                  </GlassButton>
                )}
                <GlassButton
                  size="sm"
                  disabled={togglingHiddenId === h.id}
                  onClick={() => void handleToggleHidden(h)}
                  title={h.hidden ? t('remoteHosts.showHost') : t('remoteHosts.hideHost')}
                >
                  {h.hidden ? <Eye size={13} className="mr-1" /> : <EyeOff size={13} className="mr-1" />}
                  {h.hidden ? t('remoteHosts.showHost') : t('remoteHosts.hideHost')}
                </GlassButton>
                <GlassButton size="sm" onClick={() => { setEditingId(h.id); setDialogOpen(true) }}>
                  {t('remoteHosts.editHost')}
                </GlassButton>
              </div>
            </div>
          ))}
        </div>
      )}
      <RemoteHostDialog open={dialogOpen} hostId={editingId} onClose={() => setDialogOpen(false)} onSaved={load} />
      <VaultDialog
        open={vaultDialogOpen}
        mode={vaultDialogMode}
        onOpenChange={(nextOpen) => {
          setVaultDialogOpen(nextOpen)
          if (!nextOpen) setPendingConnectHostId(null)
        }}
        onStatusChange={(next) => {
          if (next.unlocked && pendingConnectHostId) {
            const targetId = pendingConnectHostId
            setPendingConnectHostId(null)
            void handleConnect(targetId)
          }
        }}
      />
    </div>
  )
}

type Tab = 'agents' | 'personas' | 'cloud' | 'general' | 'network'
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
  git: 'settings.cloudProviderGit',
}

const CLOUD_FIELD_LABEL_KEYS: Record<string, Record<string, TranslationKey>> = {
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

function buildStoredCloudRemotePath(inputValue: string | undefined) {
  const parts = (inputValue ?? '')
    .replace(/\\/g, '/')
    .split('/')
    .map(part => part.trim())
    .filter(part => part && part !== '.')
  if (parts[parts.length - 1] !== CLOUD_REMOTE_ROOT_DIR) {
    parts.push(CLOUD_REMOTE_ROOT_DIR)
  }
  return `${parts.join('/')}/`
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
      className="group relative overflow-hidden rounded-xl p-2.5 text-left transition-all duration-200 cursor-pointer"
      style={{
        background: active ? 'var(--bg-elevated)' : 'var(--bg-surface)',
        border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
        boxShadow: active ? 'var(--shadow-card), var(--glow-accent-sm), var(--specular-top)' : 'var(--shadow-card), var(--specular-top)',
        transform: active ? 'translateY(-1px)' : 'none',
      }}
    >
      <div
        className="relative mb-2.5 h-24 overflow-hidden rounded-[10px]"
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
          className="absolute left-2.5 top-3 h-5 rounded-md"
          style={{
            width: 'calc(34% - 20px)',
            background: option.preview.sidebarSelection,
            borderLeft: `2px solid ${option.preview.accent}`,
            boxShadow: `0 6px 16px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute right-4 top-3.5 h-4 rounded-md"
          style={{
            left: '40%',
            background: option.preview.search,
            border: `1px solid ${option.preview.divider}`,
          }}
        />
        <div
          className="absolute right-10 top-10 h-10 rounded-lg"
          style={{
            left: '40%',
            background: option.preview.panel,
            border: `1px solid ${option.preview.divider}`,
            boxShadow: `0 10px 22px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute top-[50px] h-1.5 rounded-full"
          style={{
            left: '44%',
            width: '3.75rem',
            background: option.preview.text,
            opacity: 0.82,
          }}
        />
        <div
          className="absolute top-[62px] h-1.5 rounded-full"
          style={{
            left: '44%',
            width: '2.5rem',
            background: option.preview.textMuted,
            opacity: 0.58,
          }}
        />
        <div
          className="absolute bottom-3.5 right-3.5 h-8 w-8 rounded-lg"
          style={{
            background: option.preview.accent,
            boxShadow: `0 8px 20px ${option.preview.accentGlow}`,
          }}
        />
        <div
          className="absolute bottom-5 h-1.5 rounded-full"
          style={{
            left: '52%',
            width: '2.75rem',
            background: option.preview.textMuted,
            opacity: 0.42,
          }}
        />
      </div>

      <div className="flex items-start justify-between gap-2.5">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span
              className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
              style={{
                background: active ? 'var(--accent-glow)' : 'var(--bg-overlay)',
                color: active ? 'var(--accent-primary)' : 'var(--text-secondary)',
                border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
              }}
            >
              {option.icon}
            </span>
            <div className="min-w-0">
              <p className="text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>{option.label}</p>
              <p className="font-mono text-[10px] uppercase tracking-[0.14em]" style={{ color: 'var(--text-muted)' }}>{option.tone}</p>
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
          className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full"
          style={{
            background: active ? 'var(--btn-primary-bg)' : 'transparent',
            color: active ? '#ffffff' : 'var(--text-disabled)',
            border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
          }}
        >
          {active ? <Check size={12} strokeWidth={2.5} /> : <div className="h-2 w-2 rounded-full" style={{ background: 'var(--bg-overlay)' }} />}
        </span>
      </div>
    </button>
  )
}

export default function SettingsPage() {
  const { theme, setTheme } = useThemeContext()
  const { t, lang, setLang } = useLanguage()
  const [searchParams] = useSearchParams()
  const initialTab = (() => {
    const requested = searchParams.get('tab')
    if (requested === 'agents' || requested === 'personas' || requested === 'cloud' || requested === 'general' || requested === 'network') {
      return requested
    }
    return 'agents'
  })()
  const [tab, setTab] = useState<Tab>(initialTab)
  const [cfg, setCfg] = useState<any>(null)
  const [providers, setProviders] = useState<any[]>([])
  const [vaultStatus, setVaultStatus] = useState<VaultStatus>({ initialized: false, unlocked: false })
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('init')
  const [pendingEnableCloud, setPendingEnableCloud] = useState(false)
  const [personaRoots, setPersonaRoots] = useState<PersonaPlatformRoots>({ orca: '', openclaw: '', hermes: '' })
  const [savingPersonaRoots, setSavingPersonaRoots] = useState(false)
  const [addPersonaPlatform, setAddPersonaPlatform] = useState<PersonaPlatform>('orca')
  const [addPersonaPath, setAddPersonaPath] = useState('')
  const [addPersonaName, setAddPersonaName] = useState('')
  const [addingPersona, setAddingPersona] = useState(false)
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
      id: 'titanium',
      label: 'Titanium',
      tone: 'Precision Dark',
      description: t('settings.themeTitanium'),
      icon: <Cpu size={15} strokeWidth={1.75} />,
      preview: {
        shell: 'radial-gradient(ellipse at top right, rgba(56,189,248,0.16), transparent 45%), linear-gradient(180deg, #0b0e12 0%, #090b0e 100%)',
        sidebar: 'rgba(14, 18, 23, 0.96)',
        sidebarSelection: 'rgba(56, 189, 248, 0.16)',
        search: 'rgba(148, 163, 184, 0.08)',
        panel: 'rgba(19, 24, 32, 0.96)',
        accent: '#38bdf8',
        accentGlow: 'rgba(56, 189, 248, 0.22)',
        text: '#f1f5f9',
        textMuted: '#8b9bb0',
        divider: 'rgba(226, 232, 240, 0.1)',
      },
    },
    {
      id: 'forge',
      label: 'Forge',
      tone: 'Industrial Carbon',
      description: t('settings.themeForge'),
      icon: <Flame size={15} strokeWidth={1.75} />,
      preview: {
        shell: 'radial-gradient(ellipse at top right, rgba(255,90,31,0.16), transparent 45%), linear-gradient(180deg, #0d0d10 0%, #0b0b0d 100%)',
        sidebar: 'rgba(17, 17, 20, 0.96)',
        sidebarSelection: 'rgba(255, 90, 31, 0.18)',
        search: 'rgba(255, 255, 255, 0.06)',
        panel: 'rgba(22, 22, 26, 0.96)',
        accent: '#ff6a33',
        accentGlow: 'rgba(255, 90, 31, 0.24)',
        text: '#f4f4f5',
        textMuted: '#9898a6',
        divider: 'rgba(255, 255, 255, 0.1)',
      },
    },
    {
      id: 'telemetry',
      label: 'Telemetry',
      tone: 'OLED Cyber',
      description: t('settings.themeTelemetry'),
      icon: <Radar size={15} strokeWidth={1.75} />,
      preview: {
        shell: 'radial-gradient(ellipse at top right, rgba(0,229,255,0.2), transparent 45%), #04070b',
        sidebar: 'rgba(8, 14, 22, 0.96)',
        sidebarSelection: 'rgba(0, 229, 255, 0.16)',
        search: 'rgba(0, 229, 255, 0.08)',
        panel: 'rgba(13, 22, 35, 0.96)',
        accent: '#00e5ff',
        accentGlow: 'rgba(0, 229, 255, 0.26)',
        text: '#e8f7ff',
        textMuted: '#7da1b8',
        divider: 'rgba(0, 229, 255, 0.16)',
      },
    },
    {
      id: 'blueprint',
      label: 'Blueprint',
      tone: 'Swiss Daylight',
      description: t('settings.themeBlueprint'),
      icon: <Compass size={15} strokeWidth={1.75} />,
      preview: {
        shell: 'radial-gradient(ellipse at top right, rgba(0,82,255,0.1), transparent 42%), linear-gradient(180deg, #f1f4f8 0%, #eaeef4 100%)',
        sidebar: 'rgba(244, 246, 249, 0.98)',
        sidebarSelection: 'rgba(0, 82, 255, 0.14)',
        search: 'rgba(15, 23, 42, 0.06)',
        panel: 'rgba(255, 255, 255, 0.99)',
        accent: '#0052ff',
        accentGlow: 'rgba(0, 82, 255, 0.18)',
        text: '#0f172a',
        textMuted: '#526175',
        divider: 'rgba(15, 23, 42, 0.14)',
      },
    },
  ]
  const settingsPathRows = buildSettingsPathRows(cfg, appDataDir)
  const appDataDirRow = settingsPathRows.find(row => row.key === 'appDataDir')
  const repoCacheDirRow = settingsPathRows.find(row => row.key === 'repoCacheDir')

  useEffect(() => {
    Promise.all([GetConfig(), ListCloudProviders(), shell.GetAppVersion(), shell.GetLogDir(), shell.GetAppDataDir(), GetVaultStatus(), GetPersonaPlatformRoots()]).then(([c, p, v, logPath, dataPath, vStatus, pRoots]) => {
      const orderedProviders = orderCloudProviders(p ?? [])
      const synced = syncActiveCloudProfile(c)
      const currentProvider = synced?.cloud?.provider
      const hasCurrentProvider = orderedProviders.some((item: any) => item.name === currentProvider)
      const nextCfg = !hasCurrentProvider && orderedProviders.length > 0
        ? syncActiveCloudProfile({
          ...synced,
          cloud: buildCloudFromProfile(synced, orderedProviders[0].name),
        })
        : synced
      setCfg(nextCfg)
      setProviders(orderedProviders)
      setAppVersion(v as string)
      setLogDir(logPath as string)
      setAppDataDir(dataPath as string)
      setVaultStatus(vStatus)
      setPersonaRoots(pRoots ?? { orca: '', openclaw: '', hermes: '' })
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
        options={(['agents', 'personas', 'cloud', 'network', 'general'] as Tab[]).map(tabKey => {
          const labels: Record<Tab, string> = {
            agents: t('settings.tabTools'),
            personas: t('settings.tabPersonas'),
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
          <RemoteHostsSettingsCard />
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

                  <div className="mt-3">
                    <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('settings.agentHooksConfigPath')}</p>
                    <div className="flex gap-2">
                      <input
                        value={agent.hooksConfigPath ?? ''}
                        onChange={e => updateAgent(agent.name, 'hooksConfigPath', e.target.value)}
                        placeholder={t('settings.agentHooksConfigPathPlaceholder')}
                        className="input-base flex-1 font-mono"
                      />
                      <button
                        onClick={() => pickDir(dir => updateAgent(agent.name, 'hooksConfigPath', dir), agent.hooksConfigPath ?? '')}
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

                  <div className="mt-3">
                    <p className="text-sm mb-2" style={{ color: 'var(--text-muted)' }}>{t('settings.agentHooksConfigPath')}</p>
                    <GlassInput
                      size="md"
                      value={customAgentDraft.hooksConfigPath}
                      onValueChange={value => {
                        setCustomAgentError('')
                        setCustomAgentDraft(prev => ({ ...prev, hooksConfigPath: value }))
                      }}
                      placeholder={t('settings.agentHooksConfigPathPlaceholder')}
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

      {/* Personas tab */}
      {tab === 'personas' && (
        <div className="space-y-6">
          <div
            className="rounded-xl p-4 space-y-3"
            style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
          >
            <div>
              <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('personas.rootsTitle')}</p>
              <p className="mt-1 text-xs" style={{ color: 'var(--text-muted)' }}>{t('personas.rootsDesc')}</p>
            </div>
            {(['orca', 'openclaw', 'hermes'] as const).map(key => {
              const label = key === 'orca'
                ? t('personas.platformOrca')
                : key === 'openclaw'
                  ? t('personas.platformOpenClaw')
                  : t('personas.platformHermes')
              return (
                <div key={key}>
                  <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{label}</p>
                  <div className="flex gap-2">
                    <GlassInput
                      size="md"
                      value={personaRoots[key]}
                      onValueChange={val => setPersonaRoots(prev => ({ ...prev, [key]: val }))}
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
                      onClick={() => pickDir(dir => setPersonaRoots(prev => ({ ...prev, [key]: dir })), personaRoots[key])}
                    />
                  </div>
                </div>
              )
            })}
            <div className="pt-1">
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                disabled={savingPersonaRoots}
                onClick={async () => {
                  setSavingPersonaRoots(true)
                  try {
                    const saved = await SavePersonaPlatformRoots(personaRoots)
                    setPersonaRoots(saved)
                    toast.success(t('common.save'))
                  } catch (err: any) {
                    toast.error(String(err?.message ?? err))
                  } finally {
                    setSavingPersonaRoots(false)
                  }
                }}
              >
                {savingPersonaRoots ? t('common.saving') : t('common.save')}
              </GlassButton>
            </div>
          </div>

          <div
            className="rounded-xl p-4 space-y-3"
            style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
          >
            <div>
              <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('personas.addDirTitle')}</p>
              <p className="mt-1 text-xs" style={{ color: 'var(--text-muted)' }}>{t('personas.addDirDesc')}</p>
            </div>

            <div>
              <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('personas.fieldPlatform')}</p>
              <select
                value={addPersonaPlatform}
                onChange={e => setAddPersonaPlatform(e.target.value as PersonaPlatform)}
                className="rounded-lg px-3 py-2 text-sm outline-none w-full max-w-xs"
                style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
              >
                <option value="orca">Orca</option>
                <option value="openclaw">OpenClaw</option>
                <option value="hermes">Hermes Agent</option>
                <option value="custom">{t('personas.platformCustom')}</option>
              </select>
            </div>

            <div>
              <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('personas.fieldLocalPath')}</p>
              <div className="flex gap-2">
                <GlassInput
                  size="md"
                  value={addPersonaPath}
                  onValueChange={val => setAddPersonaPath(val)}
                  placeholder="~/.orca/bots/my-bot"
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
                  onClick={() => pickDir(dir => setAddPersonaPath(dir), addPersonaPath)}
                />
              </div>
            </div>

            <div>
              <p className="text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>{t('personas.fieldDisplayName')}</p>
              <GlassInput
                size="md"
                value={addPersonaName}
                onValueChange={val => setAddPersonaName(val)}
                clearLabel={t('common.clear')}
                className="w-full max-w-md"
              />
            </div>

            <div className="pt-1">
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                disabled={addingPersona || !addPersonaPath.trim()}
                onClick={async () => {
                  setAddingPersona(true)
                  try {
                    const res = await AdoptPersona({
                      platform: addPersonaPlatform,
                      localPath: addPersonaPath.trim(),
                      name: addPersonaName.trim() || undefined,
                    })
                    setAddPersonaPath('')
                    setAddPersonaName('')
                    if (res.report?.lockedSecrets?.length) {
                      toast.info(t('personas.syncHasLocked', { count: res.report.lockedSecrets.length }))
                    } else {
                      toast.success(
                        t('personas.syncCompleted', {
                          toMirror: (res.report?.localToMirror?.length ?? 0) + (res.report?.deletedFromMirror?.length ?? 0),
                          toLocal: (res.report?.mirrorToLocal?.length ?? 0) + (res.report?.deletedFromLocal?.length ?? 0),
                        }),
                      )
                    }
                  } catch (err: any) {
                    toast.error(String(err?.message ?? err))
                  } finally {
                    setAddingPersona(false)
                  }
                }}
              >
                {addingPersona ? t('common.saving') : t('personas.adopt')}
              </GlassButton>
            </div>
          </div>
        </div>
      )}

      {/* Cloud tab */}
      {tab === 'cloud' && (
        <div className="space-y-4">
          <div className="space-y-2">
            <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('settings.vaultSectionTitle')}</p>
            <VaultStatusBar
              status={vaultStatus}
              onStatusChange={setVaultStatus}
              onOpenDialog={(mode: VaultDialogMode) => {
                setVaultDialogMode(mode)
                setVaultDialogOpen(true)
              }}
            />
          </div>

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
              <div className="space-y-1.5">
                <Checkbox
                  label={t('settings.enableAutoBackup')}
                  checked={!!cfg.cloud?.enabled}
                  onChange={checked => {
                    if (checked && !vaultStatus.initialized) {
                      setPendingEnableCloud(true)
                      setVaultDialogMode('init')
                      setVaultDialogOpen(true)
                      return
                    }
                    updateActiveCloud({ enabled: checked })
                  }}
                />
                {!vaultStatus.initialized && (
                  <p className="text-xs" style={{ color: 'var(--color-warning)' }}>
                    {t('settings.cloudSyncRequiresMasterPassword')}
                  </p>
                )}
              </div>
            </>
          )}

          <VaultDialog
            open={vaultDialogOpen}
            mode={vaultDialogMode}
            onOpenChange={(nextOpen) => {
              setVaultDialogOpen(nextOpen)
              if (!nextOpen) setPendingEnableCloud(false)
            }}
            onStatusChange={(next) => {
              setVaultStatus(next)
              if (next.initialized && pendingEnableCloud) {
                setPendingEnableCloud(false)
                updateActiveCloud({ enabled: true })
              }
            }}
          />
        </div>
      )}

      {/* General tab */}
      {tab === 'general' && (
        <div className="space-y-4">
          {isWeb && <WebAccessSection onGoCloudSettings={() => setTab('cloud')} />}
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

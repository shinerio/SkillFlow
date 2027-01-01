import { useEffect, useRef, useState } from 'react'
import { AlertTriangle, Check, Loader2, Plus, RefreshCw, Server, ShieldCheck, Trash2, X } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { toast } from '@/components/liquid-glass/glass-toast'
import { useLanguage } from '../contexts/LanguageContext'
import { ToolIcon } from '../config/toolIcons'
import {
  ConnectRemoteHost,
  DeleteRemoteHost,
  GetRemoteHostDetail,
  GetVaultStatus,
  ProbeRemoteHostAgents,
  SaveRemoteHost,
  SaveRemoteHostAgents,
  TestRemoteHostConnection,
  type VaultStatus,
} from '../lib/backend'
import { createEmptyCustomAgentDraft, type CustomAgentDraft } from '../lib/agentSettings'
import {
  buildRemoteCustomAgentProfile,
  updateRemoteAgentPushDir,
  validateRemoteCustomAgentDraft,
  type DiscoveredRemoteAgent,
  type HostConnectionTestResult,
  type RemoteAgentProfile,
  type RemoteAuthMethod,
  type RemoteHostSummary,
} from '../lib/remoteHosts'
import { isVaultLockedError, isVaultNotInitializedError } from '../lib/vaultErrors'
import { VaultDialog, type VaultDialogMode } from './VaultDialog'

interface Props {
  open: boolean
  hostId?: string | null
  onClose: () => void
  onSaved: (host?: RemoteHostSummary) => void
}

const AUTH_OPTIONS: { value: RemoteAuthMethod; labelKey: string }[] = [
  { value: 'ssh_agent', labelKey: 'remoteHosts.authSSHAgent' },
  { value: 'ssh_config', labelKey: 'remoteHosts.authSSHConfig' },
  { value: 'local_key_file', labelKey: 'remoteHosts.authLocalKey' },
  { value: 'vault_key', labelKey: 'remoteHosts.authVaultKey' },
  { value: 'vault_password', labelKey: 'remoteHosts.authVaultPassword' },
]

export default function RemoteHostDialog({ open, hostId, onClose, onSaved }: Props) {
  const { t } = useLanguage()
  const [step, setStep] = useState<1 | 2>(1)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [probing, setProbing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [cleanupRemoteState, setCleanupRemoteState] = useState(false)

  const [activeHostId, setActiveHostId] = useState<string>('')
  const [name, setName] = useState('')
  const [host, setHost] = useState('')
  const [port, setPort] = useState('22')
  const [user, setUser] = useState('root')
  const [authMethod, setAuthMethod] = useState<RemoteAuthMethod>('ssh_agent')
  const [sshConfigAlias, setSshConfigAlias] = useState('')
  const [proxyJump, setProxyJump] = useState('')
  const [localKeyPath, setLocalKeyPath] = useState('')
  const [privateKeyPem, setPrivateKeyPem] = useState('')
  const [passphrase, setPassphrase] = useState('')
  const [password, setPassword] = useState('')
  const [autoSyncOnline, setAutoSyncOnline] = useState(false)
  const [trustedFingerprint, setTrustedFingerprint] = useState('')
  const [testResult, setTestResult] = useState<HostConnectionTestResult | null>(null)
  const [error, setError] = useState('')

  const [agents, setAgents] = useState<RemoteAgentProfile[]>([])
  const [discovered, setDiscovered] = useState<DiscoveredRemoteAgent[]>([])
  const [showAddCustom, setShowAddCustom] = useState(false)
  const [customDraft, setCustomDraft] = useState<CustomAgentDraft>(createEmptyCustomAgentDraft())
  const [customScanDirInput, setCustomScanDirInput] = useState('')
  const [customAgentError, setCustomAgentError] = useState('')
  const [scanDirInputs, setScanDirInputs] = useState<Record<string, string>>({})

  const [vaultStatus, setVaultStatus] = useState<VaultStatus>({ initialized: false, unlocked: false })
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('init')
  const pendingVaultActionRef = useRef<(() => void) | null>(null)

  useEffect(() => {
    if (!open) return
    setStep(1)
    setError('')
    setTestResult(null)
    setConfirmDelete(false)
    setCleanupRemoteState(false)
    setPrivateKeyPem('')
    setPassphrase('')
    setPassword('')
    setDiscovered([])
    setShowAddCustom(false)
    setCustomDraft(createEmptyCustomAgentDraft())
    setCustomScanDirInput('')
    setCustomAgentError('')
    setScanDirInputs({})
    pendingVaultActionRef.current = null
    GetVaultStatus().then(setVaultStatus).catch(() => {})

    if (!hostId) {
      setActiveHostId('')
      setName('')
      setHost('')
      setPort('22')
      setUser('ubuntu')
      setAuthMethod('ssh_agent')
      setSshConfigAlias('')
      setProxyJump('')
      setLocalKeyPath('')
      setAutoSyncOnline(false)
      setTrustedFingerprint('')
      setAgents([])
      return
    }

    let cancelled = false
    setLoading(true)
    GetRemoteHostDetail(hostId)
      .then(detail => {
        if (cancelled || !detail) return
        setActiveHostId(detail.id)
        setName(detail.name)
        setHost(detail.ssh.host || '')
        setPort(String(detail.ssh.port || 22))
        setUser(detail.ssh.user || '')
        setAuthMethod(detail.ssh.authMethod || 'ssh_agent')
        setSshConfigAlias(detail.ssh.sshConfigAlias || '')
        setProxyJump(detail.ssh.proxyJump || '')
        setLocalKeyPath(detail.localKeyPath || '')
        setAutoSyncOnline(Boolean(detail.autoSyncOnline))
        setTrustedFingerprint(detail.hostKeyFingerprint || '')
        setAgents(detail.agents ?? [])
      })
      .catch(e => {
        if (!cancelled) setError(String(e?.message ?? e ?? ''))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => { cancelled = true }
  }, [open, hostId])

  const buildSecretUpdate = () => {
    if (!password && !privateKeyPem && !passphrase) return undefined
    return {
      password: password || undefined,
      privateKeyPem: privateKeyPem || undefined,
      passphrase: passphrase || undefined,
    }
  }

  const buildSSHConfig = () => ({
    host: host.trim(),
    port: Math.max(1, parseInt(port, 10) || 22),
    user: user.trim(),
    authMethod,
    sshConfigAlias: sshConfigAlias.trim() || undefined,
    proxyJump: proxyJump.trim() || undefined,
    connectTimeoutSec: 10,
  })

  const usesVaultAuth = authMethod === 'vault_key' || authMethod === 'vault_password'

  const ensureVaultReady = async (action: () => void): Promise<boolean> => {
    try {
      const latest = await GetVaultStatus()
      setVaultStatus(latest)
      if (!latest.initialized) {
        pendingVaultActionRef.current = action
        setVaultDialogMode('init')
        setVaultDialogOpen(true)
        return false
      }
      if (!latest.unlocked) {
        pendingVaultActionRef.current = action
        setVaultDialogMode('unlock')
        setVaultDialogOpen(true)
        return false
      }
      return true
    } catch {
      return true
    }
  }

  const handleVaultStatusChange = (next: VaultStatus) => {
    setVaultStatus(next)
    if (next.unlocked) {
      const pending = pendingVaultActionRef.current
      pendingVaultActionRef.current = null
      pending?.()
    }
  }

  const runTest = async (overrideFingerprint?: string) => {
    if (usesVaultAuth) {
      const ready = await ensureVaultReady(() => { void runTest(overrideFingerprint) })
      if (!ready) return
    }
    setTesting(true)
    setError('')
    try {
      const res = await TestRemoteHostConnection({
        hostId: activeHostId || undefined,
        ssh: buildSSHConfig(),
        localKeyPath: localKeyPath.trim() || undefined,
        trustedFingerprint: overrideFingerprint ?? (trustedFingerprint.trim() || undefined),
        secretUpdate: buildSecretUpdate(),
      })
      if (!res.ok && res.vaultLocked) {
        const latest = await GetVaultStatus().catch(() => vaultStatus)
        setVaultStatus(latest)
        pendingVaultActionRef.current = () => { void runTest(overrideFingerprint) }
        setVaultDialogMode(latest.initialized ? 'unlock' : 'init')
        setVaultDialogOpen(true)
      }
      setTestResult(res)
      if (res.ok && res.fingerprint) {
        setTrustedFingerprint(res.fingerprint)
      }
    } catch (e: any) {
      if (isVaultNotInitializedError(e) || isVaultLockedError(e)) {
        pendingVaultActionRef.current = () => { void runTest(overrideFingerprint) }
        setVaultDialogMode(isVaultNotInitializedError(e) ? 'init' : 'unlock')
        setVaultDialogOpen(true)
      } else {
        setError(String(e?.message ?? e ?? ''))
      }
    } finally {
      setTesting(false)
    }
  }

  const runProbe = async (targetHostId: string, existingAgents: RemoteAgentProfile[]) => {
    setProbing(true)
    setError('')
    try {
      await ConnectRemoteHost(targetHostId)
      const items = await ProbeRemoteHostAgents(targetHostId)
      setDiscovered(items ?? [])
      const existingByName = new Map(existingAgents.map(a => [a.name.toLowerCase(), a]))
      const merged: RemoteAgentProfile[] = (items ?? []).map(d => {
        const prev = existingByName.get(d.name.toLowerCase())
        if (prev) return prev
        return {
          name: d.name,
          kind: d.kind,
          scanDirs: d.scanDirs ?? [],
          pushDir: d.pushDir ?? '',
          memoryPath: d.memoryPath ?? '',
          rulesDir: d.rulesDir ?? '',
          agentsDir: d.agentsDir ?? '',
          mcpConfigPath: d.mcpConfigPath ?? '',
          hooksConfigPath: d.hooksConfigPath ?? '',
          enabled: d.existsOnHost,
          custom: false,
        }
      })
      for (const prev of existingAgents) {
        if (prev.custom && !merged.some(m => m.name.toLowerCase() === prev.name.toLowerCase())) {
          merged.push(prev)
        }
      }
      setAgents(merged)
    } catch (e: any) {
      if (isVaultNotInitializedError(e) || isVaultLockedError(e)) {
        pendingVaultActionRef.current = () => { void runProbe(targetHostId, existingAgents) }
        setVaultDialogMode(isVaultNotInitializedError(e) ? 'init' : 'unlock')
        setVaultDialogOpen(true)
      } else {
        setError(String(e?.message ?? e ?? ''))
      }
    } finally {
      setProbing(false)
    }
  }

  const handleSaveStep1 = async (goToProbe: boolean) => {
    if (!name.trim()) {
      setError(t('remoteHosts.namePlaceholder'))
      return
    }
    const secretUpdate = buildSecretUpdate()
    if (usesVaultAuth && (secretUpdate || goToProbe)) {
      const ready = await ensureVaultReady(() => { void handleSaveStep1(goToProbe) })
      if (!ready) return
    }
    setSaving(true)
    setError('')
    try {
      const saved = await SaveRemoteHost({
        id: activeHostId || undefined,
        name: name.trim(),
        enabled: true,
        autoSyncOnline,
        ssh: buildSSHConfig(),
        localKeyPath: localKeyPath.trim() || undefined,
        trustedFingerprint: trustedFingerprint.trim() || undefined,
        secretUpdate,
      })
      setActiveHostId(saved.id)
      if (goToProbe) {
        setStep(2)
        await runProbe(saved.id, agents)
      } else {
        toast.success(t('remoteHosts.saved'))
        onSaved(saved)
        onClose()
      }
    } catch (e: any) {
      if (isVaultNotInitializedError(e) || isVaultLockedError(e)) {
        pendingVaultActionRef.current = () => { void handleSaveStep1(goToProbe) }
        setVaultDialogMode(isVaultNotInitializedError(e) ? 'init' : 'unlock')
        setVaultDialogOpen(true)
      } else {
        setError(String(e?.message ?? e ?? ''))
      }
    } finally {
      setSaving(false)
    }
  }

  const handleSaveAgents = async () => {
    if (!activeHostId) return
    setSaving(true)
    setError('')
    try {
      const saved = await SaveRemoteHostAgents(activeHostId, agents)
      toast.success(t('remoteHosts.saved'))
      onSaved(saved)
      onClose()
    } catch (e: any) {
      setError(String(e?.message ?? e ?? ''))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async () => {
    if (!activeHostId) return
    setDeleting(true)
    setError('')
    try {
      await DeleteRemoteHost(activeHostId, cleanupRemoteState)
      toast.success(t('remoteHosts.deleted'))
      onSaved()
      onClose()
    } catch (e: any) {
      setError(String(e?.message ?? e ?? ''))
    } finally {
      setDeleting(false)
    }
  }

  const discoveredExistsMap = new Map(discovered.map(d => [d.name.toLowerCase(), d.existsOnHost]))

  return (
    <GlassDialog open={open} dismissible={!saving && !deleting} onOpenChange={(next) => { if (!next && !saving && !deleting) onClose() }}>
      <GlassDialogContent className="w-[min(640px,calc(100%-2rem))] max-h-[86vh] flex flex-col">
        <GlassDialogTitle className="flex items-center gap-2">
          <Server size={18} />
          <span>{activeHostId ? t('remoteHosts.editHost') : t('remoteHosts.addHost')}</span>
        </GlassDialogTitle>
        <GlassDialogDescription>{t('remoteHosts.desc')}</GlassDialogDescription>

        {/* Step tabs */}
        <div className="flex items-center gap-2 mt-1">
          <button
            type="button"
            onClick={() => setStep(1)}
            className="px-3 py-1 rounded-lg text-xs font-medium cursor-pointer transition-colors"
            style={{
              background: step === 1 ? 'var(--accent-primary)' : 'var(--bg-hover)',
              color: step === 1 ? '#fff' : 'var(--text-secondary)',
            }}
          >
            {t('remoteHosts.stepConnection')}
          </button>
          <button
            type="button"
            disabled={!activeHostId}
            onClick={() => { if (activeHostId) setStep(2) }}
            className="px-3 py-1 rounded-lg text-xs font-medium cursor-pointer transition-colors disabled:opacity-40"
            style={{
              background: step === 2 ? 'var(--accent-primary)' : 'var(--bg-hover)',
              color: step === 2 ? '#fff' : 'var(--text-secondary)',
            }}
          >
            {t('remoteHosts.stepAgents')}
          </button>
        </div>

        {error && (
          <div
            className="rounded-xl px-3 py-2 text-xs mt-2"
            style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}
          >
            {error}
          </div>
        )}

        {loading ? (
          <div className="py-10 flex items-center justify-center gap-2 text-sm" style={{ color: 'var(--text-muted)' }}>
            <Loader2 size={16} className="animate-spin" />
            <span>{t('common.loading')}</span>
          </div>
        ) : step === 1 ? (
          <div className="flex-1 min-h-0 overflow-y-auto space-y-3 mt-3 pr-1">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <label className="block text-xs space-y-1">
                <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.name')}</span>
                <input
                  value={name}
                  onChange={e => setName(e.target.value)}
                  placeholder={t('remoteHosts.namePlaceholder')}
                  className="input-base w-full rounded-xl px-3 py-2 text-sm"
                />
              </label>
              <label className="block text-xs space-y-1">
                <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.authMethod')}</span>
                <select
                  value={authMethod}
                  onChange={e => setAuthMethod(e.target.value as RemoteAuthMethod)}
                  className="input-base w-full rounded-xl px-3 py-2 text-sm"
                >
                  {AUTH_OPTIONS.map(opt => (
                    <option key={opt.value} value={opt.value}>{t(opt.labelKey as any)}</option>
                  ))}
                </select>
              </label>
            </div>

            {authMethod === 'ssh_config' ? (
              <label className="block text-xs space-y-1">
                <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.sshConfigAlias')}</span>
                <input
                  value={sshConfigAlias}
                  onChange={e => { setSshConfigAlias(e.target.value); if (!host) setHost(e.target.value) }}
                  placeholder="prod-gpu-01"
                  className="input-base w-full rounded-xl px-3 py-2 text-sm"
                />
              </label>
            ) : (
              <div className="grid grid-cols-12 gap-3">
                <label className="col-span-6 block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.host')}</span>
                  <input
                    value={host}
                    onChange={e => setHost(e.target.value)}
                    placeholder={t('remoteHosts.hostPlaceholder')}
                    className="input-base w-full rounded-xl px-3 py-2 text-sm"
                  />
                </label>
                <label className="col-span-2 block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.port')}</span>
                  <input
                    value={port}
                    onChange={e => setPort(e.target.value)}
                    className="input-base w-full rounded-xl px-3 py-2 text-sm"
                  />
                </label>
                <label className="col-span-4 block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.user')}</span>
                  <input
                    value={user}
                    onChange={e => setUser(e.target.value)}
                    className="input-base w-full rounded-xl px-3 py-2 text-sm"
                  />
                </label>
              </div>
            )}

            <label className="block text-xs space-y-1">
              <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.proxyJump')}</span>
              <input
                value={proxyJump}
                onChange={e => setProxyJump(e.target.value)}
                placeholder={t('remoteHosts.proxyJumpPlaceholder')}
                className="input-base w-full rounded-xl px-3 py-2 text-sm"
              />
            </label>

            {authMethod === 'local_key_file' && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <label className="block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.localKeyPath')}</span>
                  <input
                    value={localKeyPath}
                    onChange={e => setLocalKeyPath(e.target.value)}
                    placeholder="~/.ssh/id_ed25519"
                    className="input-base w-full rounded-xl px-3 py-2 text-sm font-mono"
                  />
                </label>
                <label className="block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.passphrase')}</span>
                  <input
                    type="password"
                    value={passphrase}
                    onChange={e => setPassphrase(e.target.value)}
                    className="input-base w-full rounded-xl px-3 py-2 text-sm"
                  />
                </label>
              </div>
            )}

            {authMethod === 'vault_key' && (
              <div className="space-y-2">
                <label className="block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.privateKeyPem')}</span>
                  <textarea
                    rows={4}
                    value={privateKeyPem}
                    onChange={e => setPrivateKeyPem(e.target.value)}
                    placeholder={t('remoteHosts.privateKeyPlaceholder')}
                    className="input-base w-full rounded-xl px-3 py-2 text-xs font-mono"
                  />
                </label>
                <label className="block text-xs space-y-1">
                  <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.passphrase')}</span>
                  <input
                    type="password"
                    value={passphrase}
                    onChange={e => setPassphrase(e.target.value)}
                    className="input-base w-full rounded-xl px-3 py-2 text-sm"
                  />
                </label>
              </div>
            )}

            {authMethod === 'vault_password' && (
              <label className="block text-xs space-y-1">
                <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.password')}</span>
                <input
                  type="password"
                  value={password}
                  onChange={e => setPassword(e.target.value)}
                  placeholder={t('remoteHosts.passwordPlaceholder')}
                  className="input-base w-full rounded-xl px-3 py-2 text-sm"
                />
              </label>
            )}

            <label className="flex items-center gap-2 text-xs pt-1 cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
              <Checkbox size="sm" checked={autoSyncOnline} onChange={(next) => setAutoSyncOnline(Boolean(next))} />
              <span>{t('remoteHosts.autoSyncOnline')}</span>
            </label>

            {/* Test result & TOFU verification */}
            <div className="pt-1 space-y-2">
              <div className="flex items-center gap-2">
                <GlassButton size="sm" disabled={testing} onClick={() => void runTest()}>
                  {testing ? <Loader2 size={14} className="animate-spin mr-1" /> : <ShieldCheck size={14} className="mr-1" />}
                  {testing ? t('remoteHosts.testing') : t('remoteHosts.testConnection')}
                </GlassButton>
              </div>

              {testResult?.ok && (
                <div className="rounded-xl px-3 py-2 text-xs flex items-center gap-2" style={{ background: 'rgba(66, 184, 131, 0.12)', color: 'var(--color-success)' }}>
                  <Check size={14} />
                  <span>
                    {t('remoteHosts.testSuccess', {
                      os: testResult.remoteOs || 'linux',
                      home: testResult.remoteHome || '~',
                      ms: String(testResult.latencyMs ?? 0),
                    })}
                  </span>
                </div>
              )}

              {testResult && !testResult.ok && testResult.needsHostKeyTrust && (
                <div className="rounded-xl p-3 text-xs space-y-2" style={{ background: 'rgba(245, 166, 35, 0.12)', border: '1px solid rgba(245, 166, 35, 0.3)' }}>
                  <p className="font-semibold flex items-center gap-1.5" style={{ color: 'var(--color-warning)' }}>
                    <AlertTriangle size={14} />
                    {t('remoteHosts.tofuTitle')}
                  </p>
                  <p style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.tofuDesc')}</p>
                  <code className="block rounded-lg px-2.5 py-1.5 font-mono text-[11px] break-all" style={{ background: 'var(--bg-elevated)', color: 'var(--text-primary)' }}>
                    {testResult.keyType} {testResult.fingerprint}
                  </code>
                  <GlassButton
                    size="sm"
                    material="tinted"
                    className="bg-[var(--btn-primary-bg)] text-white"
                    onClick={() => {
                      const fp = testResult.fingerprint || ''
                      setTrustedFingerprint(fp)
                      void runTest(fp)
                    }}
                  >
                    {t('remoteHosts.trustAndRetry')}
                  </GlassButton>
                </div>
              )}

              {testResult && !testResult.ok && testResult.hostKeyMismatch && (
                <div className="rounded-xl p-3 text-xs space-y-2" style={{ background: 'rgba(224, 123, 123, 0.14)', border: '1px solid rgba(224, 123, 123, 0.35)' }}>
                  <p className="font-semibold flex items-center gap-1.5" style={{ color: 'var(--color-error)' }}>
                    <AlertTriangle size={14} />
                    {t('remoteHosts.mismatchTitle')}
                  </p>
                  <p style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.mismatchDesc')}</p>
                  <code className="block rounded-lg px-2.5 py-1.5 font-mono text-[11px] break-all" style={{ background: 'var(--bg-elevated)', color: 'var(--text-primary)' }}>
                    {testResult.fingerprint}
                  </code>
                  <GlassButton
                    size="sm"
                    onClick={() => {
                      const fp = testResult.fingerprint || ''
                      setTrustedFingerprint(fp)
                      void runTest(fp)
                    }}
                  >
                    {t('remoteHosts.trustNewFingerprint')}
                  </GlassButton>
                </div>
              )}

              {testResult && !testResult.ok && !testResult.needsHostKeyTrust && !testResult.hostKeyMismatch && (
                <div className="rounded-xl px-3 py-2 text-xs" style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)' }}>
                  {testResult.vaultLocked ? t('remoteHosts.vaultLockedHint') : testResult.error}
                </div>
              )}
            </div>

            {activeHostId && confirmDelete && (
              <div className="rounded-xl p-3 text-xs space-y-2" style={{ background: 'rgba(224, 123, 123, 0.12)', border: '1px solid rgba(224, 123, 123, 0.3)' }}>
                <p className="font-medium" style={{ color: 'var(--color-error)' }}>
                  {t('remoteHosts.deleteConfirm', { name })}
                </p>
                <label className="flex items-center gap-2 cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
                  <Checkbox size="sm" checked={cleanupRemoteState} onChange={(next) => setCleanupRemoteState(Boolean(next))} />
                  <span>{t('remoteHosts.cleanupRemoteState')}</span>
                </label>
                <div className="flex items-center gap-2">
                  <GlassButton size="sm" material="tinted" className="bg-[var(--color-error)] text-white" disabled={deleting} onClick={() => void handleDelete()}>
                    {deleting ? t('common.loading') : t('common.confirm')}
                  </GlassButton>
                  <GlassButton size="sm" onClick={() => setConfirmDelete(false)}>
                    {t('common.cancel')}
                  </GlassButton>
                </div>
              </div>
            )}
          </div>
        ) : (
          <div className="flex-1 min-h-0 overflow-y-auto space-y-2 mt-3 pr-1">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                {probing ? t('remoteHosts.probing') : `${agents.filter(a => a.enabled).length} / ${agents.length}`}
              </p>
              <div className="flex items-center gap-2">
                <GlassButton
                  size="sm"
                  onClick={() => {
                    setCustomAgentError('')
                    setCustomScanDirInput('')
                    setCustomDraft(createEmptyCustomAgentDraft())
                    setShowAddCustom(prev => !prev)
                  }}
                >
                  <Plus size={13} className="mr-1" />
                  {t('remoteHosts.addCustomAgent')}
                </GlassButton>
                <GlassButton size="sm" disabled={probing} onClick={() => void runProbe(activeHostId, agents)}>
                  <RefreshCw size={13} className={probing ? 'animate-spin mr-1' : 'mr-1'} />
                  {t('remoteHosts.probeAgents')}
                </GlassButton>
              </div>
            </div>

            {showAddCustom && (
              <div
                className="rounded-xl p-3 space-y-2.5"
                style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold" style={{ color: 'var(--text-primary)' }}>
                    {t('remoteHosts.addCustomAgent')}
                  </span>
                  <button
                    type="button"
                    onClick={() => setShowAddCustom(false)}
                    className="p-0.5 rounded hover:bg-[var(--bg-hover)] cursor-pointer"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    <X size={14} />
                  </button>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11px]">
                  <label className="block space-y-1 sm:col-span-2">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.customAgentName')}</span>
                    <input
                      value={customDraft.name}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, name: e.target.value }))
                      }}
                      placeholder={t('remoteHosts.customAgentNamePlaceholder')}
                      className="input-base w-full rounded-lg px-2 py-1"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathPushDir')}</span>
                    <input
                      value={customDraft.pushDir}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, pushDir: e.target.value }))
                      }}
                      placeholder="~/.agent/skills"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathMemory')}</span>
                    <input
                      value={customDraft.memoryPath}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, memoryPath: e.target.value }))
                      }}
                      placeholder="~/.agent/AGENTS.md"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathRulesDir')}</span>
                    <input
                      value={customDraft.rulesDir}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, rulesDir: e.target.value }))
                      }}
                      placeholder="~/.agent/rules"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathAgentsDir')}</span>
                    <input
                      value={customDraft.agentsDir}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, agentsDir: e.target.value }))
                      }}
                      placeholder="~/.agent/agents"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <label className="block space-y-1 sm:col-span-2">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathMcpConfig')}</span>
                    <input
                      value={customDraft.mcpConfigPath}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, mcpConfigPath: e.target.value }))
                      }}
                      placeholder="~/.agent/mcp.json"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <label className="block space-y-1 sm:col-span-2">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathHooksConfig')}</span>
                    <input
                      value={customDraft.hooksConfigPath}
                      onChange={e => {
                        setCustomAgentError('')
                        setCustomDraft(prev => ({ ...prev, hooksConfigPath: e.target.value }))
                      }}
                      placeholder="~/.agent/hooks.json"
                      className="input-base w-full rounded-lg px-2 py-1 font-mono"
                    />
                  </label>
                  <div className="space-y-1 sm:col-span-2">
                    <span style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.pathScanDirs')}</span>
                    {customDraft.scanDirs.map((dir, i) => (
                      <div key={i} className="flex items-center gap-1.5">
                        <input
                          value={dir}
                          onChange={e => {
                            const next = [...customDraft.scanDirs]
                            next[i] = e.target.value
                            setCustomDraft(prev => ({ ...prev, scanDirs: next }))
                          }}
                          className="input-base flex-1 rounded-lg px-2 py-1 font-mono"
                        />
                        <button
                          type="button"
                          onClick={() => setCustomDraft(prev => ({ ...prev, scanDirs: prev.scanDirs.filter((_, idx) => idx !== i) }))}
                          className="p-1 rounded hover:bg-[var(--bg-hover)] cursor-pointer"
                          style={{ color: 'var(--text-muted)' }}
                        >
                          <X size={12} />
                        </button>
                      </div>
                    ))}
                    <div className="flex items-center gap-1.5">
                      <input
                        value={customScanDirInput}
                        onChange={e => setCustomScanDirInput(e.target.value)}
                        onKeyDown={e => {
                          if (e.key === 'Enter') {
                            e.preventDefault()
                            const p = customScanDirInput.trim()
                            if (p && !customDraft.scanDirs.includes(p)) {
                              setCustomDraft(prev => ({ ...prev, scanDirs: [...prev.scanDirs, p] }))
                              setCustomScanDirInput('')
                            }
                          }
                        }}
                        placeholder={t('remoteHosts.scanDirPlaceholder')}
                        className="input-base flex-1 rounded-lg px-2 py-1 font-mono"
                      />
                      <GlassButton
                        size="sm"
                        onClick={() => {
                          const p = customScanDirInput.trim()
                          if (p && !customDraft.scanDirs.includes(p)) {
                            setCustomDraft(prev => ({ ...prev, scanDirs: [...prev.scanDirs, p] }))
                            setCustomScanDirInput('')
                          }
                        }}
                      >
                        <Plus size={12} />
                      </GlassButton>
                    </div>
                  </div>
                </div>
                {customAgentError && (
                  <p className="text-xs" style={{ color: 'var(--color-error)' }}>{customAgentError}</p>
                )}
                <div className="flex justify-end gap-2">
                  <GlassButton size="sm" onClick={() => setShowAddCustom(false)}>
                    {t('common.cancel')}
                  </GlassButton>
                  <GlassButton
                    size="sm"
                    material="tinted"
                    className="bg-[var(--btn-primary-bg)] text-white"
                    onClick={() => {
                      const pendingScan = customScanDirInput.trim()
                      const draftToSave: CustomAgentDraft = pendingScan && !customDraft.scanDirs.includes(pendingScan)
                        ? { ...customDraft, scanDirs: [...customDraft.scanDirs, pendingScan] }
                        : customDraft
                      const validation = validateRemoteCustomAgentDraft(draftToSave, agents)
                      if (!validation.ok) {
                        if (validation.reason === 'duplicate_name') {
                          setCustomAgentError(t('remoteHosts.customAgentDuplicate'))
                        } else if (validation.reason === 'name_required') {
                          setCustomAgentError(t('remoteHosts.customAgentNameRequired'))
                        } else {
                          setCustomAgentError(t('remoteHosts.customAgentPathRequired'))
                        }
                        return
                      }
                      const profile = buildRemoteCustomAgentProfile(draftToSave)
                      setAgents(prev => [...prev, profile])
                      setCustomDraft(createEmptyCustomAgentDraft())
                      setCustomScanDirInput('')
                      setCustomAgentError('')
                      setShowAddCustom(false)
                    }}
                  >
                    {t('settings.addCustomToolSave')}
                  </GlassButton>
                </div>
              </div>
            )}

            {agents.map((ag, idx) => {
              const detected = discoveredExistsMap.get(ag.name.toLowerCase())
              const scanInputVal = scanDirInputs[ag.name] ?? ''
              return (
                <div
                  key={ag.name}
                  className="rounded-xl p-3 space-y-2"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <label className="flex items-center gap-2 cursor-pointer">
                      <Checkbox
                        size="sm"
                        checked={ag.enabled}
                        onChange={(next) => {
                          const updated = [...agents]
                          updated[idx] = { ...ag, enabled: Boolean(next) }
                          setAgents(updated)
                        }}
                      />
                      <ToolIcon name={ag.kind || ag.name} size={18} />
                      <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{ag.name}</span>
                      {ag.custom && (
                        <span
                          className="text-[10px] px-1.5 py-0.5 rounded-full"
                          style={{ background: 'var(--bg-hover)', color: 'var(--text-secondary)' }}
                        >
                          {t('remoteHosts.customBadge')}
                        </span>
                      )}
                    </label>
                    <div className="flex items-center gap-1.5">
                      {detected !== undefined && (
                        <span
                          className="text-[11px] px-2 py-0.5 rounded-full"
                          style={{
                            background: detected ? 'rgba(66, 184, 131, 0.14)' : 'var(--bg-hover)',
                            color: detected ? 'var(--color-success)' : 'var(--text-muted)',
                          }}
                        >
                          {detected ? t('remoteHosts.detectedOnHost') : t('remoteHosts.notDetected')}
                        </span>
                      )}
                      {ag.custom && (
                        <button
                          type="button"
                          onClick={() => setAgents(prev => prev.filter((_, i) => i !== idx))}
                          className="p-1 rounded hover:bg-[var(--bg-hover)] cursor-pointer"
                          style={{ color: 'var(--text-muted)' }}
                          title={t('common.delete')}
                        >
                          <Trash2 size={13} />
                        </button>
                      )}
                    </div>
                  </div>
                  {ag.enabled && (
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11px]">
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathPushDir')}</span>
                        <input
                          value={ag.pushDir}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = updateRemoteAgentPushDir(ag, e.target.value)
                            setAgents(next)
                          }}
                          placeholder="~/.agent/skills"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathMemory')}</span>
                        <input
                          value={ag.memoryPath}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = { ...ag, memoryPath: e.target.value }
                            setAgents(next)
                          }}
                          placeholder="~/.agent/AGENTS.md"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathRulesDir')}</span>
                        <input
                          value={ag.rulesDir}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = { ...ag, rulesDir: e.target.value }
                            setAgents(next)
                          }}
                          placeholder="~/.agent/rules"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <label className="block space-y-0.5">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathAgentsDir')}</span>
                        <input
                          value={ag.agentsDir}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = { ...ag, agentsDir: e.target.value }
                            setAgents(next)
                          }}
                          placeholder="~/.agent/agents"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <label className="block space-y-0.5 sm:col-span-2">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathMcpConfig')}</span>
                        <input
                          value={ag.mcpConfigPath}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = { ...ag, mcpConfigPath: e.target.value }
                            setAgents(next)
                          }}
                          placeholder="~/.agent/mcp.json"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <label className="block space-y-0.5 sm:col-span-2">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathHooksConfig')}</span>
                        <input
                          value={ag.hooksConfigPath ?? ''}
                          onChange={e => {
                            const next = [...agents]
                            next[idx] = { ...ag, hooksConfigPath: e.target.value }
                            setAgents(next)
                          }}
                          placeholder="~/.agent/hooks.json"
                          className="input-base w-full rounded-lg px-2 py-1 font-mono"
                        />
                      </label>
                      <div className="space-y-1 sm:col-span-2">
                        <span style={{ color: 'var(--text-muted)' }}>{t('remoteHosts.pathScanDirs')}</span>
                        {(ag.scanDirs ?? []).map((dir, sIdx) => (
                          <div key={sIdx} className="flex items-center gap-1.5">
                            <input
                              value={dir}
                              onChange={e => {
                                const next = [...agents]
                                const dirs = [...(ag.scanDirs ?? [])]
                                dirs[sIdx] = e.target.value
                                next[idx] = { ...ag, scanDirs: dirs }
                                setAgents(next)
                              }}
                              className="input-base flex-1 rounded-lg px-2 py-1 font-mono"
                            />
                            <button
                              type="button"
                              onClick={() => {
                                const next = [...agents]
                                next[idx] = { ...ag, scanDirs: (ag.scanDirs ?? []).filter((_, i) => i !== sIdx) }
                                setAgents(next)
                              }}
                              className="p-1 rounded hover:bg-[var(--bg-hover)] cursor-pointer"
                              style={{ color: 'var(--text-muted)' }}
                            >
                              <X size={12} />
                            </button>
                          </div>
                        ))}
                        <div className="flex items-center gap-1.5">
                          <input
                            value={scanInputVal}
                            onChange={e => setScanDirInputs(prev => ({ ...prev, [ag.name]: e.target.value }))}
                            onKeyDown={e => {
                              if (e.key === 'Enter') {
                                e.preventDefault()
                                const p = scanInputVal.trim()
                                if (p && !(ag.scanDirs ?? []).includes(p)) {
                                  const next = [...agents]
                                  next[idx] = { ...ag, scanDirs: [...(ag.scanDirs ?? []), p] }
                                  setAgents(next)
                                  setScanDirInputs(prev => ({ ...prev, [ag.name]: '' }))
                                }
                              }
                            }}
                            placeholder={t('remoteHosts.scanDirPlaceholder')}
                            className="input-base flex-1 rounded-lg px-2 py-1 font-mono"
                          />
                          <GlassButton
                            size="sm"
                            onClick={() => {
                              const p = scanInputVal.trim()
                              if (p && !(ag.scanDirs ?? []).includes(p)) {
                                const next = [...agents]
                                next[idx] = { ...ag, scanDirs: [...(ag.scanDirs ?? []), p] }
                                setAgents(next)
                                setScanDirInputs(prev => ({ ...prev, [ag.name]: '' }))
                              }
                            }}
                          >
                            <Plus size={12} />
                          </GlassButton>
                        </div>
                      </div>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}

        <GlassDialogFooter className="mt-3 flex items-center justify-between gap-2">
          <div>
            {activeHostId && step === 1 && !confirmDelete && (
              <GlassButton size="sm" material="clear" onClick={() => setConfirmDelete(true)}>
                <Trash2 size={14} className="mr-1" />
                {t('remoteHosts.deleteHost')}
              </GlassButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <GlassButton size="sm" disabled={saving} onClick={onClose}>
              {t('common.cancel')}
            </GlassButton>
            {step === 1 ? (
              <>
                <GlassButton size="sm" disabled={saving} onClick={() => void handleSaveStep1(false)}>
                  {t('common.save')}
                </GlassButton>
                <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" disabled={saving} onClick={() => void handleSaveStep1(true)}>
                  {saving && <Loader2 size={14} className="animate-spin mr-1" />}
                  {t('remoteHosts.saveAndProbe')}
                </GlassButton>
              </>
            ) : (
              <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" disabled={saving} onClick={() => void handleSaveAgents()}>
                {saving && <Loader2 size={14} className="animate-spin mr-1" />}
                {t('remoteHosts.saveAgents')}
              </GlassButton>
            )}
          </div>
        </GlassDialogFooter>
      </GlassDialogContent>
      <VaultDialog
        open={vaultDialogOpen}
        mode={vaultDialogMode}
        onOpenChange={(nextOpen) => {
          setVaultDialogOpen(nextOpen)
          if (!nextOpen) {
            pendingVaultActionRef.current = null
          }
        }}
        onStatusChange={handleVaultStatusChange}
      />
    </GlassDialog>
  )
}

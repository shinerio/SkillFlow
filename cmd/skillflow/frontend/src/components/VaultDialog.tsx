import { useEffect, useState } from 'react'
import { KeyRound, Lock, ShieldCheck, Unlock } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogIcon,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { toast } from '@/components/liquid-glass/glass-toast'
import { useLanguage } from '../contexts/LanguageContext'
import {
  ChangeVaultPassword,
  InitializeVault,
  LockVault,
  UnlockVault,
  type VaultStatus,
} from '../lib/backend'

export type VaultDialogMode = 'init' | 'unlock' | 'change'

interface VaultDialogProps {
  open: boolean
  mode: VaultDialogMode
  onOpenChange: (open: boolean) => void
  onStatusChange: (status: VaultStatus) => void
}

export function VaultDialog({ open, mode, onOpenChange, onStatusChange }: VaultDialogProps) {
  const { t } = useLanguage()
  const [oldPassword, setOldPassword] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) {
      setOldPassword('')
      setPassword('')
      setConfirmPassword('')
      setError('')
    }
  }, [open, mode])

  const title = mode === 'init'
    ? t('vault.titleInit')
    : mode === 'unlock'
      ? t('vault.titleUnlock')
      : t('vault.titleChange')

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')

    if (mode === 'init' || mode === 'change') {
      if (password.length < 6) {
        setError(t('vault.passwordTooShort'))
        return
      }
      if (password !== confirmPassword) {
        setError(t('vault.passwordMismatch'))
        return
      }
    }

    setSubmitting(true)
    try {
      let next: VaultStatus
      if (mode === 'init') {
        next = await InitializeVault(password)
        toast.success(t('vault.initSuccess'))
      } else if (mode === 'unlock') {
        next = await UnlockVault(password)
        toast.success(t('vault.unlockSuccess'))
      } else {
        next = await ChangeVaultPassword(oldPassword, password)
        toast.success(t('vault.changeSuccess'))
      }
      onStatusChange(next)
      onOpenChange(false)
    } catch (err: any) {
      setError(String(err?.message ?? err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <GlassDialog open={open} onOpenChange={onOpenChange}>
      <GlassDialogContent className="w-[min(28rem,calc(100%-2rem))]">
        <GlassDialogIcon>
          {mode === 'unlock'
            ? <Unlock style={{ color: 'var(--accent-primary)' }} />
            : <KeyRound style={{ color: 'var(--accent-primary)' }} />}
        </GlassDialogIcon>
        <GlassDialogTitle>{title}</GlassDialogTitle>
        <GlassDialogDescription>{t('vault.memoryOnlyHint')}</GlassDialogDescription>

        <form onSubmit={handleSubmit} className="flex flex-col gap-3">
          {mode === 'change' && (
            <label className="flex flex-col gap-1 text-xs">
              <span style={{ color: 'var(--text-secondary)' }}>{t('vault.oldPasswordLabel')}</span>
              <input
                type="password"
                autoComplete="current-password"
                value={oldPassword}
                onChange={e => setOldPassword(e.target.value)}
                required
                className="rounded-lg px-3 py-2 text-sm outline-none"
                style={{
                  background: 'var(--bg-surface)',
                  border: '1px solid var(--border-base)',
                  color: 'var(--text-primary)',
                }}
              />
            </label>
          )}

          <label className="flex flex-col gap-1 text-xs">
            <span style={{ color: 'var(--text-secondary)' }}>
              {mode === 'change' ? t('vault.newPasswordLabel') : t('vault.passwordLabel')}
            </span>
            <input
              type="password"
              autoComplete={mode === 'unlock' ? 'current-password' : 'new-password'}
              value={password}
              onChange={e => setPassword(e.target.value)}
              required
              autoFocus
              className="rounded-lg px-3 py-2 text-sm outline-none"
              style={{
                background: 'var(--bg-surface)',
                border: '1px solid var(--border-base)',
                color: 'var(--text-primary)',
              }}
            />
          </label>

          {(mode === 'init' || mode === 'change') && (
            <label className="flex flex-col gap-1 text-xs">
              <span style={{ color: 'var(--text-secondary)' }}>{t('vault.confirmPasswordLabel')}</span>
              <input
                type="password"
                autoComplete="new-password"
                value={confirmPassword}
                onChange={e => setConfirmPassword(e.target.value)}
                required
                className="rounded-lg px-3 py-2 text-sm outline-none"
                style={{
                  background: 'var(--bg-surface)',
                  border: '1px solid var(--border-base)',
                  color: 'var(--text-primary)',
                }}
              />
            </label>
          )}

          {error && (
            <div
              className="rounded-lg px-3 py-2 text-xs"
              style={{
                color: 'var(--color-error)',
                background: 'rgba(248,113,113,0.1)',
                border: '1px solid rgba(248,113,113,0.3)',
              }}
            >
              {error}
            </div>
          )}

          <GlassDialogFooter>
            <GlassButton type="button" size="sm" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </GlassButton>
            <GlassButton type="submit" size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" disabled={submitting}>
              {submitting ? t('common.saving') : t('common.confirm')}
            </GlassButton>
          </GlassDialogFooter>
        </form>
      </GlassDialogContent>
    </GlassDialog>
  )
}

interface VaultStatusBarProps {
  status: VaultStatus
  onStatusChange: (status: VaultStatus) => void
  onOpenDialog: (mode: VaultDialogMode) => void
  compact?: boolean
}

export function VaultStatusBar({ status, onStatusChange, onOpenDialog, compact = false }: VaultStatusBarProps) {
  const { t } = useLanguage()

  const handleLock = async () => {
    const next = await LockVault()
    onStatusChange(next)
    toast.success(t('vault.lockSuccess'))
  }

  const tone = !status.initialized
    ? { color: 'var(--text-muted)', bg: 'var(--bg-elevated)', label: t('vault.statusUninitialized'), Icon: KeyRound }
    : status.unlocked
      ? { color: 'var(--color-success)', bg: 'rgba(74,222,128,0.12)', label: t('vault.statusUnlocked'), Icon: ShieldCheck }
      : { color: 'var(--color-warning)', bg: 'rgba(251,191,36,0.12)', label: t('vault.statusLocked'), Icon: Lock }

  return (
    <div
      className={`flex flex-wrap items-center justify-between gap-2 rounded-xl ${compact ? 'px-3 py-2' : 'px-4 py-3'}`}
      style={{
        background: 'var(--bg-surface)',
        border: '1px solid var(--border-base)',
      }}
    >
      <div className="flex items-center gap-2.5 min-w-0">
        <span
          className="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium shrink-0"
          style={{ color: tone.color, background: tone.bg }}
        >
          <tone.Icon size={13} />
          {tone.label}
        </span>
        {!compact && (
          <span className="text-xs truncate" style={{ color: 'var(--text-muted)' }}>
            {t('vault.memoryOnlyHint')}
          </span>
        )}
      </div>

      <div className="flex items-center gap-2 shrink-0">
        {!status.initialized ? (
          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => onOpenDialog('init')}>
            {t('vault.actionInit')}
          </GlassButton>
        ) : status.unlocked ? (
          <>
            <GlassButton size="sm" onClick={() => onOpenDialog('change')}>
              {t('vault.actionChange')}
            </GlassButton>
            <GlassButton size="sm" onClick={handleLock}>
              {t('vault.actionLock')}
            </GlassButton>
          </>
        ) : (
          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => onOpenDialog('unlock')}>
            {t('vault.actionUnlock')}
          </GlassButton>
        )}
      </div>
    </div>
  )
}

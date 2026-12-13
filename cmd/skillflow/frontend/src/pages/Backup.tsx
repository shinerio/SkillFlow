import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { register } from '../lib/shell'
import { Cloud, Download, RefreshCw, Upload, UserRoundCog } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import { toast } from '@/components/liquid-glass/glass-toast'
import { useLanguage } from '../contexts/LanguageContext'
import { subscribeToEvents } from '../lib/wailsEvents'
import { BackupNow, GetConfig, GetLastBackupChanges, GetLastBackupCompletedAt, ListPersonas, RestoreFromCloud } from '../lib/backend'

type BackupChange = {
  path: string
  size: number
  action: string
}

function normalizeChanges(input: any): BackupChange[] {
  return (input ?? [])
    .map((item: any) => {
      const path = item?.path ?? item?.Path ?? ''
      const rawSize = item?.size ?? item?.Size ?? 0
      const size = typeof rawSize === 'number' ? rawSize : Number(rawSize) || 0
      const action = item?.action ?? item?.Action ?? ''
      return { path, size, action }
    })
    .filter((item: BackupChange) => item.path !== '')
}

function parseCompletedPayload(data: string): { files: BackupChange[]; completedAt: string } {
  try {
    const payload = JSON.parse(data)
    return {
      files: normalizeChanges(payload?.files ?? payload?.Files ?? []),
      completedAt: payload?.completedAt ?? payload?.CompletedAt ?? '',
    }
  } catch {
    return { files: [], completedAt: '' }
  }
}

function actionTone(action: string) {
  if (action === 'deleted') {
    return {
      color: 'var(--color-error)',
      background: 'rgba(248,113,113,0.12)',
    }
  }
  if (action === 'added') {
    return {
      color: 'var(--color-success)',
      background: 'rgba(74,222,128,0.12)',
    }
  }
  return {
    color: 'var(--accent-primary)',
    background: 'rgba(99,102,241,0.12)',
  }
}

export default function Backup() {
  const { t, lang } = useLanguage()
  const navigate = useNavigate()
  const [files, setFiles] = useState<BackupChange[]>([])
  const [resultStatus, setResultStatus] = useState<'idle' | 'done' | 'error'>('idle')
  const [pushing, setPushing] = useState(false)
  const [pulling, setPulling] = useState(false)
  const [currentFile, setCurrentFile] = useState('')
  const [cloudEnabled, setCloudEnabled] = useState(false)
  const [isGit, setIsGit] = useState(false)
  const [lastCompletedAt, setLastCompletedAt] = useState('')
  const [unboundPersonasCount, setUnboundPersonasCount] = useState(0)
  const [loading, setLoading] = useState(true)

  // Latest provider/language for the event handlers, which subscribe once on mount.
  const notifyContextRef = useRef({ isGit, t })
  useEffect(() => { notifyContextRef.current = { isGit, t } }, [isGit, t])

  const noticeToastID = useRef<string | null>(null)
  const dismissNotice = useCallback(() => {
    if (noticeToastID.current) {
      toast.dismiss(noticeToastID.current)
      noticeToastID.current = null
    }
  }, [])
  const showNotice = useCallback((tone: 'success' | 'error', message: string, description?: string) => {
    dismissNotice()
    const options = description ? { description } : undefined
    noticeToastID.current = tone === 'success' ? toast.success(message, options) : toast.error(message, options)
  }, [dismissNotice])

  const formatCompletedAt = (value: string) => {
    if (!value) return ''
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return ''
    return new Intl.DateTimeFormat(lang === 'zh' ? 'zh-CN' : 'en-US', {
      dateStyle: 'medium',
      timeStyle: 'medium',
    }).format(date)
  }

  const loadLastChanges = async () => {
    const [result, completedAt, personas] = await Promise.all([
      GetLastBackupChanges(),
      GetLastBackupCompletedAt(),
      ListPersonas().catch(() => []),
    ])
    setFiles(normalizeChanges(result))
    setLastCompletedAt(completedAt ?? '')
    setUnboundPersonasCount((personas ?? []).filter(p => !p.bound).length)
  }

  useEffect(() => {
    let active = true

    Promise.all([GetConfig(), GetLastBackupChanges(), GetLastBackupCompletedAt(), ListPersonas().catch(() => [])])
      .then(([cfg, changes, completedAt, personas]) => {
        if (!active) return
        setCloudEnabled(cfg?.cloud?.enabled ?? false)
        setIsGit(cfg?.cloud?.provider === 'git')
        setFiles(normalizeChanges(changes))
        setLastCompletedAt(completedAt ?? '')
        setUnboundPersonasCount((personas ?? []).filter(p => !p.bound).length)
      })
      .finally(() => {
        if (active) setLoading(false)
      })

    const cleanup = subscribeToEvents(register, [
      ['backup.progress', (data: string) => {
        try { setCurrentFile(JSON.parse(data).currentFile ?? '') } catch {}
      }],
      ['backup.completed', (data: string) => {
        const payload = parseCompletedPayload(data)
        setResultStatus('done')
        setFiles(payload.files)
        setLastCompletedAt(payload.completedAt)
        setCurrentFile('')
        const { isGit: git, t: tt } = notifyContextRef.current
        showNotice('success', git ? tt('backup.gitDone') : tt('backup.done'))
      }],
      ['backup.failed', (data?: string) => {
        setResultStatus('error')
        const { isGit: git, t: tt } = notifyContextRef.current
        showNotice('error', git ? tt('backup.gitFailed') : tt('backup.failed'), typeof data === 'string' && data.trim() ? data.trim() : undefined)
      }],
      ['git.sync.completed', (data: string) => {
        const payload = parseCompletedPayload(data)
        setResultStatus('done')
        setFiles(payload.files)
        setLastCompletedAt(payload.completedAt)
        setCurrentFile('')
        const { isGit: git, t: tt } = notifyContextRef.current
        showNotice('success', git ? tt('backup.gitDone') : tt('backup.done'))
      }],
      ['git.sync.failed', (data?: string) => {
        setResultStatus('error')
        const { isGit: git, t: tt } = notifyContextRef.current
        showNotice('error', git ? tt('backup.gitFailed') : tt('backup.failed'), typeof data === 'string' && data.trim() ? data.trim() : undefined)
      }],
    ])

    return () => {
      active = false
      cleanup()
    }
  }, [])

  return (
    <div className="p-8 max-w-2xl">
      <h2 className="text-lg font-semibold mb-6 flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
        <Cloud size={18} /> {t('backup.title')}
      </h2>

      {loading && (
        <p className="mb-6 text-sm" style={{ color: 'var(--text-muted)' }}>
          {t('common.loading')}
        </p>
      )}

      {!loading && !cloudEnabled && (
        <div
          className="rounded-xl p-4 mb-6 text-sm"
          style={{
            background: 'rgba(251,191,36,0.1)',
            border: '1px solid rgba(251,191,36,0.3)',
            color: 'var(--color-warning)',
          }}
        >
          {t('backup.notEnabled')}
        </div>
      )}

      <div className="flex flex-wrap gap-3 mb-8">
        <GlassButton
          size="md"
          material="tinted"
          className="bg-[var(--btn-primary-bg)] text-white"
          icon={pushing ? <RefreshCw className="animate-spin" /> : <Upload />}
          iconPosition="start"
          onClick={async () => {
            setPushing(true)
            setResultStatus('idle')
            setCurrentFile('')
            try {
              await BackupNow()
            } catch (err: any) {
              setResultStatus('error')
              const msg = typeof err === 'string' ? err : (err?.message ?? '')
              showNotice('error', isGit ? t('backup.gitFailed') : t('backup.failed'), msg || undefined)
            } finally {
              setPushing(false)
            }
          }}
          disabled={!cloudEnabled || pushing || pulling}
        >
          {pushing ? t('backup.backingUp', { file: currentFile }) : t('backup.backupNow')}
        </GlassButton>
        <GlassButton
          size="md"
          icon={pulling ? <RefreshCw className="animate-spin" /> : <Download />}
          iconPosition="start"
          onClick={async () => {
            setPulling(true)
            setResultStatus('idle')
            try {
              await RestoreFromCloud()
              await loadLastChanges()
              setResultStatus('done')
              showNotice('success', isGit ? t('backup.gitDone') : t('backup.done'))
            } catch (err: any) {
              setResultStatus('error')
              const msg = typeof err === 'string' ? err : (err?.message ?? '')
              showNotice('error', isGit ? t('backup.gitFailed') : t('backup.failed'), msg || undefined)
            } finally {
              setPulling(false)
            }
          }}
          disabled={!cloudEnabled || pushing || pulling}
        >
          {pulling ? t('backup.pulling') : (isGit ? t('backup.pullRemote') : t('backup.restore'))}
        </GlassButton>
        <GlassButton
          size="md"
          icon={<RefreshCw />}
          iconPosition="start"
          onClick={loadLastChanges}
        >
          {t('backup.refresh')}
        </GlassButton>
      </div>

      {unboundPersonasCount > 0 && (
        <div
          className="mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl px-4 py-3 text-xs"
          style={{
            background: 'rgba(99,102,241,0.08)',
            border: '1px solid var(--border-accent)',
            color: 'var(--text-primary)',
          }}
        >
          <span className="inline-flex items-center gap-2 leading-relaxed">
            <UserRoundCog size={15} className="shrink-0" style={{ color: 'var(--accent-primary)' }} />
            <span>{t('backup.unboundPersonasHint', { count: unboundPersonasCount })}</span>
          </span>
          <GlassButton
            size="sm"
            material="tinted"
            className="bg-[var(--btn-primary-bg)] text-white"
            onClick={() => navigate('/personas')}
          >
            {t('backup.goToPersonas')}
          </GlassButton>
        </div>
      )}

      {lastCompletedAt && (
        <p className="mb-4 text-sm" style={{ color: 'var(--text-muted)' }}>
          {t('backup.lastSyncAt', { time: formatCompletedAt(lastCompletedAt) })}
        </p>
      )}

      {files.length > 0 && (
        <div>
          <p className="text-sm mb-3" style={{ color: 'var(--text-muted)' }}>
            {isGit ? t('backup.gitChanges') : t('backup.cloudChanges')} ({files.length})
          </p>
          <div
            className="max-h-96 overflow-y-auto rounded-xl divide-y"
            style={{ border: '1px solid var(--border-base)', borderColor: 'var(--border-base)' }}
          >
            {files.map((f, i) => {
              const tone = actionTone(f.action)
              return (
                <div
                  key={`${f.path}-${f.action}-${i}`}
                  className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm"
                  style={{ borderColor: 'var(--border-base)' }}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="rounded-full px-2 py-0.5 text-[10px] uppercase tracking-[0.08em]"
                      style={tone}
                    >
                      {t(`backup.action.${f.action || 'modified'}` as any)}
                    </span>
                    <span className="min-w-0 truncate font-mono text-xs" style={{ color: 'var(--text-secondary)' }}>
                      {f.path}
                    </span>
                  </div>
                  <span className="shrink-0 text-xs" style={{ color: 'var(--text-muted)' }}>
                    {f.action === 'deleted' ? t('backup.deleted') : `${(f.size / 1024).toFixed(1)} KB`}
                  </span>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {resultStatus === 'done' && files.length === 0 && (
        <p className="text-sm" style={{ color: 'var(--text-muted)' }}>
          {t('backup.noChanges')}
        </p>
      )}
    </div>
  )
}

import { useEffect, useMemo, useState } from 'react'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { toast } from '@/components/liquid-glass/glass-toast'
import { ToolIcon } from '../config/toolIcons'
import { useLanguage } from '../contexts/LanguageContext'
import {
  GetSkillInstallStatus,
  InstallSkillToAgents,
  ListSkillInstallTargets,
  UninstallSkillFromAgents,
} from '../lib/backend'
import {
  buildSkillInstallRows,
  diffSkillInstallSelection,
  hasSkillInstallChanges,
  initialSkillInstallSelection,
  summarizeSkillInstallDiff,
  type SkillInstallMode,
  type SkillInstallRow,
} from '../lib/skillInstall'
import { groupTargetsByHost } from '../lib/remoteHosts'

interface Props {
  skill: any | null
  globalMode: SkillInstallMode
  resolveConflictSkill?: (skillId: string) => { name: string; category: string } | undefined
  onClose: () => void
  onSaved: () => void
}

const agentDisplayName: Record<string, string> = {
  'claude-code': 'Claude Code',
  copilot: 'Copilot',
  antigravity: 'Antigravity',
  opencode: 'OpenCode',
  pi: 'Pi',
  'deepseek-harness': 'DeepSeek Harness',
}

// Manage-install dialog mirroring the Subagents pane, extended with the
// install-record specifics of issue #104: read-only per-row mode badges,
// unmanaged-content warnings, same-name conflict blocking and a single
// confirmation for the install/uninstall delta.
export default function SkillInstallDialog({ skill, globalMode, resolveConflictSkill, onClose, onSaved }: Props) {
  const { t } = useLanguage()
  const [rows, setRows] = useState<SkillInstallRow[]>([])
  const [selection, setSelection] = useState<Set<string>>(new Set())
  const [initialSelection, setInitialSelection] = useState<Set<string>>(new Set())
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [error, setError] = useState('')

  const skillId = skill?.id ?? null

  useEffect(() => {
    if (!skillId) return
    let active = true
    setLoading(true)
    setError('')
    setRows([])
    setSelection(new Set())
    setInitialSelection(new Set())
    Promise.all([ListSkillInstallTargets(), GetSkillInstallStatus(skillId)])
      .then(([targets, statuses]) => {
        if (!active) return
        const nextRows = buildSkillInstallRows(targets ?? [], statuses ?? [])
        const initial = initialSkillInstallSelection(nextRows)
        setRows(nextRows)
        setInitialSelection(initial)
        setSelection(new Set(initial))
      })
      .catch(e => {
        if (active) setError(String(e?.message ?? e ?? ''))
      })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [skillId])

  const diff = useMemo(
    () => diffSkillInstallSelection(initialSelection, selection, rows),
    [initialSelection, selection, rows],
  )
  const summary = useMemo(() => summarizeSkillInstallDiff(diff, rows), [diff, rows])

  const modeLabel = (mode: SkillInstallMode) =>
    t(mode === 'copy' ? 'dashboard.install.modeCopy' : 'dashboard.install.modeSymlink')

  const setTarget = (agentName: string, next: boolean) => {
    setSelection(prev => {
      const nextSet = new Set(prev)
      if (next) nextSet.add(agentName)
      else nextSet.delete(agentName)
      return nextSet
    })
  }

  const handleSavePress = () => {
    if (!hasSkillInstallChanges(diff)) {
      onClose()
      return
    }
    setConfirmOpen(true)
  }

  const handleConfirm = async () => {
    if (!skillId || saving) return
    setSaving(true)
    setError('')
    try {
      if (diff.toUninstall.length > 0) {
        await UninstallSkillFromAgents(skillId, diff.toUninstall)
      }
      let downgradedAgents: string[] = []
      let rejectedAgents: string[] = []
      if (diff.toInstall.length > 0) {
        const result = await InstallSkillToAgents(skillId, diff.toInstall)
        downgradedAgents = (result?.Results ?? []).filter(entry => entry.downgraded).map(entry => entry.agentName)
        rejectedAgents = (result?.Conflicts ?? []).map(entry => entry.agentName)
      }
      setConfirmOpen(false)
      if (rejectedAgents.length > 0) {
        setError(t('dashboard.install.conflictRejected', { agents: rejectedAgents.join(', ') }))
        return
      }
      if (downgradedAgents.length > 0) {
        toast.info(t('dashboard.install.downgradedNotice', { agents: downgradedAgents.join(', ') }))
      }
      onSaved()
      onClose()
      toast.success(t('dashboard.install.saved'))
    } catch (e: any) {
      setConfirmOpen(false)
      setError(t('dashboard.install.failed', { msg: String(e?.message ?? e ?? '') }))
    } finally {
      setSaving(false)
    }
  }

  return (
    <>
      <GlassDialog
        open={skill !== null}
        dismissible={!saving}
        onOpenChange={(next, details) => {
          if (next) return
          // Save keeps the pane open until handleConfirm finishes (success
          // closes it, failure keeps it up with the error inline).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!saving) onClose()
        }}
      >
        <GlassDialogContent className="w-[min(480px,calc(100%-2rem))]">
          <GlassDialogTitle>{t('dashboard.install.title')}</GlassDialogTitle>
          {skill && (
            <>
              <p className="text-sm font-medium">{skill.name}</p>
              <GlassDialogDescription>{t('dashboard.install.desc')}</GlassDialogDescription>
              <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                {t('dashboard.install.modeHint', { mode: modeLabel(globalMode) })}
              </p>
              {error && (
                <div
                  className="rounded-xl px-3 py-2 text-xs"
                  style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}
                >
                  {error}
                </div>
              )}
              {loading ? (
                <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
              ) : rows.length === 0 ? (
                <p className="text-sm" style={{ color: 'var(--color-warning)' }}>{t('dashboard.install.emptyTargets')}</p>
              ) : (
                <div className="min-h-0 flex flex-col gap-2 overflow-y-auto">
                  {(() => {
                    const groups = groupTargetsByHost(rows, t('remoteHosts.localHost'))
                    const showHeaders = groups.some(g => !g.isLocal)
                    return groups.map(group => (
                      <div key={group.hostId} className="flex flex-col gap-1">
                        {showHeaders && (
                          <div className="flex items-center justify-between px-1 pt-1 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                            <span>{group.hostName}</span>
                            {!group.isLocal && (
                              <span
                                className="rounded-full px-1.5 py-0.5 text-[10px]"
                                style={{
                                  background: group.hostState === 'connected' ? 'rgba(66, 184, 131, 0.14)' : 'var(--bg-hover)',
                                  color: group.hostState === 'connected' ? 'var(--color-success)' : 'var(--text-muted)',
                                }}
                              >
                                {group.hostState === 'connected' ? t('remoteHosts.stateConnected') : t('remoteHosts.stateDisconnected')}
                              </span>
                            )}
                          </div>
                        )}
                        {group.items.map((row) => {
                          const checked = selection.has(row.agentName)
                          const isRemote = row.isLocal === false
                          const rowMode: SkillInstallMode = isRemote ? 'copy' : (row.installed ? (row.mode ?? globalMode) : globalMode)
                          const conflict = row.nameConflict ? resolveConflictSkill?.(row.conflictSkillId) : undefined
                          const iconKey = row.agentKind || row.displayName || row.agentName
                          const label = agentDisplayName[iconKey] ?? row.displayName ?? row.agentName
                          return (
                            <div
                              key={row.agentName}
                              className="flex flex-col gap-1 px-3 py-2 rounded-lg text-sm"
                              style={{
                                background: 'var(--bg-base)',
                                border: '1px solid var(--border-base)',
                                color: 'var(--text-primary)',
                                opacity: row.nameConflict ? 0.6 : 1,
                              }}
                            >
                              <div
                                onClick={() => { if (!saving && !row.nameConflict) setTarget(row.agentName, !checked) }}
                                className={`flex items-center gap-3 ${row.nameConflict ? 'cursor-not-allowed' : 'cursor-pointer'}`}
                              >
                                <ToolIcon name={iconKey} size={22} />
                                <span onClick={event => event.stopPropagation()}>
                                  <Checkbox
                                    size="sm"
                                    label={label}
                                    checked={checked}
                                    disabled={saving || row.nameConflict}
                                    onChange={next => setTarget(row.agentName, next)}
                                  />
                                </span>
                                <span className="flex-1" />
                                {row.outdated && (
                                  <span
                                    className="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
                                    style={{ color: 'var(--color-warning)', background: 'rgba(245, 166, 35, 0.14)' }}
                                  >
                                    {t('remoteHosts.outdatedBadge')}
                                  </span>
                                )}
                                <span
                                  className="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
                                  style={{ color: 'var(--text-muted)', background: 'var(--bg-overlay)', border: '1px solid var(--border-base)' }}
                                  title={t('dashboard.install.modeHint', { mode: modeLabel(rowMode) })}
                                >
                                  {modeLabel(rowMode)}
                                </span>
                                <span className="shrink-0 text-[10px] truncate max-w-[140px]" style={{ color: 'var(--text-muted)' }} title={row.dir}>{row.dir}</span>
                              </div>
                              {(row.unmanagedExists || row.foreignLink) && (
                                <p className="text-[11px] pl-[34px]" style={{ color: 'var(--color-warning)' }}>
                                  {t('dashboard.install.unmanagedWarning')}
                                </p>
                              )}
                              {row.nameConflict && (
                                <p className="text-[11px] pl-[34px]" style={{ color: 'var(--color-warning)' }}>
                                  {conflict
                                    ? t('dashboard.install.nameConflictNamed', { name: conflict.name, category: conflict.category })
                                    : t('dashboard.install.nameConflict')}
                                </p>
                              )}
                            </div>
                          )
                        })}
                      </div>
                    ))
                  })()}
                </div>
              )}
              <GlassDialogFooter>
                <GlassDialogClose onClick={onClose} disabled={saving}>
                  {t('common.cancel')}
                </GlassDialogClose>
                <GlassDialogClose variant="solid" onClick={handleSavePress} disabled={saving || loading || rows.length === 0}>
                  {saving ? t('common.saving') : t('common.confirm')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Single confirmation for the whole install/uninstall delta. */}
      <GlassDialog
        open={confirmOpen}
        dismissible={!saving}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!saving) setConfirmOpen(false)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogTitle>{t('dashboard.install.confirmTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {t('dashboard.install.confirmSummary', { installCount: summary.installCount, uninstallCount: summary.uninstallCount })}
          </GlassDialogDescription>
          {summary.unmanagedOverwriteCount > 0 && (
            <p className="text-xs" style={{ color: 'var(--color-warning)' }}>
              {t('dashboard.install.unmanagedWarning')}
            </p>
          )}
          {summary.copyRemovalCount > 0 && (
            <p className="text-xs" style={{ color: 'var(--color-warning)' }}>
              {t('dashboard.install.copyRemoveWarning')}
            </p>
          )}
          {summary.symlinkRemovalCount > 0 && (
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
              {t('dashboard.install.symlinkRemoveWarning')}
            </p>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setConfirmOpen(false)} disabled={saving}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => { void handleConfirm() }} disabled={saving}>
              {saving ? t('common.saving') : t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </>
  )
}

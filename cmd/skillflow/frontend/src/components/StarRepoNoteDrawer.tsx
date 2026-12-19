import { useEffect, useMemo, useState } from 'react'
import { ExternalLink, FileText, RefreshCw, X } from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
import { toast } from '@/components/liquid-glass/glass-toast'
import { renderMemoryMarkdown } from '../lib/memoryMarkdown'
import { shell } from '../lib/shell'
import { MoveStarRepoSubGroup, UpdateStarRepoNote, type StarRepoItem } from '../lib/backend'
import { useLanguage } from '../contexts/LanguageContext'

const uncategorizedSelectValue = '__none__'

interface Props {
  repo: StarRepoItem | null
  subGroups: string[]
  onClose: () => void
  onUpdated: (updated: StarRepoItem) => Promise<void> | void
}

export default function StarRepoNoteDrawer({ repo, subGroups, onClose, onUpdated }: Props) {
  const { t } = useLanguage()
  const [tab, setTab] = useState<'preview' | 'edit'>('preview')
  const [content, setContent] = useState('')
  const [saving, setSaving] = useState(false)
  const [movingSubGroup, setMovingSubGroup] = useState(false)
  const [closeConfirmOpen, setCloseConfirmOpen] = useState(false)

  useEffect(() => {
    if (!repo) return
    const initialNote = repo.note ?? ''
    setContent(initialNote)
    setTab(initialNote.trim() ? 'preview' : 'edit')
    setCloseConfirmOpen(false)
  }, [repo?.kind, repo?.url, repo?.note])

  const dirty = repo !== null && content !== (repo.note ?? '')

  const previewHtml = useMemo(
    () => (content.trim() ? renderMemoryMarkdown(content) : ''),
    [content],
  )

  const handleSave = async (closeAfter = false) => {
    if (!repo || saving) return
    setSaving(true)
    try {
      const updated = await UpdateStarRepoNote(repo.kind, repo.url, content)
      toast.success(t('starred.noteSaved'))
      await onUpdated(updated ?? { ...repo, note: content })
      if (closeAfter) {
        setCloseConfirmOpen(false)
        onClose()
      }
    } catch (e: any) {
      toast.error(t('starred.noteSaveFailed', { error: String(e?.message ?? e) }))
    } finally {
      setSaving(false)
    }
  }

  const handleSubGroupChange = async (value: string | null) => {
    if (!repo || movingSubGroup) return
    const nextSubGroup = !value || value === uncategorizedSelectValue ? '' : value
    if ((repo.subGroup ?? '') === nextSubGroup) return
    setMovingSubGroup(true)
    try {
      const updated = await MoveStarRepoSubGroup(repo.kind, repo.url, nextSubGroup)
      toast.success(t('starred.repoMoved', {
        subGroup: nextSubGroup || t('starred.subGroupUncategorized'),
      }))
      await onUpdated(updated ?? { ...repo, subGroup: nextSubGroup })
    } catch (e: any) {
      toast.error(t('starred.repoMoveFailed', { error: String(e?.message ?? e) }))
    } finally {
      setMovingSubGroup(false)
    }
  }

  const requestClose = () => {
    if (dirty) {
      setCloseConfirmOpen(true)
      return
    }
    onClose()
  }

  useEffect(() => {
    if (!repo) return
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        if (dirty && !saving) {
          void handleSave(false)
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [repo, dirty, saving, content])

  if (!repo) return null

  const source = repo.source || ''
  const host = source.includes('/') ? source.split('/')[0] : ''
  const displayName = repo.name || source || repo.url

  return (
    <>
      <aside
        className="w-[460px] max-w-[52vw] flex flex-col shrink-0 h-full"
        style={{
          background: 'var(--bg-surface)',
          borderLeft: '1px solid var(--border-base)',
        }}
      >
        <div
          className="px-4 py-3.5 flex items-start justify-between gap-2"
          style={{ borderBottom: '1px solid var(--border-base)' }}
        >
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2 min-w-0">
              <FileText size={14} className="shrink-0" style={{ color: 'var(--accent-primary)' }} />
              <h3 className="text-sm font-medium truncate" style={{ color: 'var(--text-primary)' }} title={displayName}>
                {displayName}
              </h3>
            </div>
            <div className="flex items-center gap-2 mt-1 min-w-0">
              {host && (
                <span
                  className="text-[11px] px-1.5 py-0.5 rounded shrink-0"
                  style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)' }}
                >
                  {host}
                </span>
              )}
              <span className="text-[11px] truncate" style={{ color: 'var(--text-muted)' }} title={repo.url}>
                {repo.source || repo.url}
              </span>
            </div>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <GlassButton
              size="sm"
              material="tinted"
              className="w-8 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
              aria-label={t('starred.openInBrowser')}
              title={t('starred.openInBrowser')}
              onClick={() => { void shell.OpenURL(repo.source ? `https://${repo.source}` : repo.url) }}
            >
              <ExternalLink size={14} />
            </GlassButton>
            <GlassButton
              size="sm"
              material="tinted"
              className="w-8 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
              aria-label={t('common.close')}
              onClick={requestClose}
            >
              <X size={14} />
            </GlassButton>
          </div>
        </div>

        <div
          className="px-4 py-2.5 flex items-center justify-between gap-3 flex-wrap"
          style={{ borderBottom: '1px solid var(--border-base)' }}
        >
          <GlassTabs
            aria-label={`${t('memory.previewTab')} / ${t('memory.editTab')}`}
            size="sm"
            value={tab}
            onValueChange={value => setTab(value as 'preview' | 'edit')}
            highlightClassName="bg-[var(--bg-elevated)]"
            options={[
              { value: 'preview', label: t('memory.previewTab') },
              { value: 'edit', label: t('memory.editTab') },
            ]}
          />
          {subGroups.length > 0 && (
            <div className="flex items-center gap-1.5 min-w-[150px]">
              <span className="text-[11px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                {t('starred.subGroupLabel')}
              </span>
              <GlassSelect
                label={<span className="sr-only">{t('starred.subGroupLabel')}</span>}
                className="w-40"
                value={repo.subGroup || uncategorizedSelectValue}
                disabled={movingSubGroup}
                onValueChange={value => { void handleSubGroupChange(value) }}
                options={[
                  { value: uncategorizedSelectValue, label: t('starred.subGroupUncategorized') },
                  ...subGroups.map(s => ({ value: s, label: s })),
                ]}
              />
            </div>
          )}
        </div>

        <div className="flex-1 overflow-auto min-h-0">
          {tab === 'edit' ? (
            <textarea
              value={content}
              onChange={e => setContent(e.target.value)}
              placeholder={t('starred.notePlaceholder')}
              className="w-full h-full resize-none outline-none p-4 text-sm leading-relaxed"
              style={{
                background: 'transparent',
                color: 'var(--text-primary)',
                fontFamily: 'monospace',
                minHeight: 240,
              }}
            />
          ) : (
            <div className="p-4">
              {previewHtml ? (
                <div
                  className="memory-markdown-preview"
                  dangerouslySetInnerHTML={{ __html: previewHtml }}
                />
              ) : (
                <p className="text-sm" style={{ color: 'var(--text-muted)' }}>
                  {t('starred.noteEmpty')}
                </p>
              )}
            </div>
          )}
        </div>

        <div
          className="p-4 flex items-center gap-2"
          style={{ borderTop: '1px solid var(--border-base)' }}
        >
          <GlassButton
            size="md"
            material="tinted"
            className="w-full bg-[var(--btn-primary-bg)] text-white"
            icon={saving ? <RefreshCw className="animate-spin" /> : undefined}
            iconPosition="start"
            onClick={() => { void handleSave(false) }}
            disabled={saving || !dirty}
          >
            {saving ? t('common.saving') : t('common.save')}
          </GlassButton>
        </div>
      </aside>

      <GlassDialog open={closeConfirmOpen} onOpenChange={open => { if (!open) setCloseConfirmOpen(false) }}>
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogTitle>{t('starred.noteUnsavedTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.noteUnsavedDesc')}</GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose
              onClick={() => {
                setCloseConfirmOpen(false)
                onClose()
              }}
            >
              {t('starred.discardChanges')}
            </GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              disabled={saving}
              onClick={() => { void handleSave(true) }}
            >
              {t('starred.saveAndClose')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </>
  )
}

import { useEffect, useRef, useState } from 'react'
import { Check, Copy, FolderOpenDot } from 'lucide-react'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { shell } from '../lib/shell'
import { ReadSkillFileContent } from '../lib/backend'
import { useLanguage } from '../contexts/LanguageContext'
import { copyTextToClipboard } from '../lib/clipboard'
import { buildSkillDetailInfo, formatSkillTimestamp } from '../lib/skillDetail'
import { useSharedElementTransition } from '../hooks/useSharedElementTransition'

interface Props {
  skill: any | null
  onClose: () => void
  onManage: (skill: any) => void
}

// Skill detail dialog mirroring the Subagents detail pane: metadata rows +
// SKILL.md preview + a "manage install" entry at the bottom (issue #104).
export default function SkillDetailDialog({ skill, onClose, onManage }: Props) {
  const { t, lang } = useLanguage()
  const [content, setContent] = useState('')
  const [loading, setLoading] = useState(false)
  const [copied, setCopied] = useState(false)
  const paneRef = useRef<HTMLDivElement>(null)
  const contentRef = useRef<HTMLDivElement>(null)

  const skillId = skill?.id ?? null
  const skillPath = skill?.path ?? ''

  // Render-phase reset: a newly opened skill starts loading synchronously,
  // so the shared element morph waits for the pane's settled height instead
  // of racing the content fetch.
  const [loadedSkillId, setLoadedSkillId] = useState<string | null>(null)
  if (skillId !== loadedSkillId) {
    setLoadedSkillId(skillId)
    setContent('')
    setLoading(Boolean(skillId && skillPath))
  }

  // Shared element transition: the pane morphs from the clicked card's
  // position/size/corner radius and returns along the same path on close.
  const { requestClose } = useSharedElementTransition({
    open: skill !== null,
    ready: !loading,
    paneRef,
    contentRef,
    getSource: () => skillId
      ? document.querySelector<HTMLElement>(`[data-skill-card-id="${CSS.escape(String(skillId))}"]`)
      : null,
    onClosed: onClose,
  })

  useEffect(() => {
    if (!skillId || !skillPath) return
    let active = true
    ReadSkillFileContent(skillPath)
      .then(text => { if (active) setContent(text ?? '') })
      .catch(() => { if (active) setContent('') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [skillId, skillPath])

  const info = skill ? buildSkillDetailInfo(skill) : null
  const locale = lang === 'zh' ? 'zh-CN' : 'en-US'
  const sourceLabel = info?.source === 'github' ? t('common.sourceGitHub') : t('common.sourceManual')
  const importedAt = formatSkillTimestamp(info?.installedAt, locale)
  const lastUpdateErrorAt = formatSkillTimestamp(info?.lastUpdateErrorAt, locale)

  const handleCopy = async () => {
    try {
      await copyTextToClipboard(content)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch { /* ignore */ }
  }

  return (
    <GlassDialog open={skill !== null} onOpenChange={next => { if (!next) requestClose() }}>
      <GlassDialogContent ref={paneRef} className="w-[min(560px,calc(100%-2rem))]">
        {skill && info && (
        <div ref={contentRef} className="flex min-h-0 flex-col gap-4">
        <GlassDialogTitle>{info.name}</GlassDialogTitle>
        <GlassDialogDescription>
          {info.category}{info.category ? ' · ' : ''}{sourceLabel}
        </GlassDialogDescription>

        <div className="flex flex-col gap-1.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
          {info.source === 'github' && info.sourceUrl && (
            <div className="flex items-start gap-2">
              <span className="shrink-0 w-16" style={{ color: 'var(--text-muted)' }}>{t('dashboard.detail.repo')}</span>
              <span className="min-w-0 break-all font-mono">{info.sourceUrl}</span>
            </div>
          )}
          {info.source === 'github' && info.sourceSubPath && (
            <div className="flex items-start gap-2">
              <span className="shrink-0 w-16" style={{ color: 'var(--text-muted)' }}>{t('dashboard.detail.subPath')}</span>
              <span className="min-w-0 break-all font-mono">{info.sourceSubPath}</span>
            </div>
          )}
          {importedAt && (
            <div className="flex items-start gap-2">
              <span className="shrink-0 w-16" style={{ color: 'var(--text-muted)' }}>{t('dashboard.detail.importedAt')}</span>
              <span>{importedAt}</span>
            </div>
          )}
        </div>

        {info.lastUpdateError && (
          <div
            className="rounded-xl px-3 py-2 text-xs"
            style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}
          >
            <p className="font-medium">{t('dashboard.detail.lastUpdateError')}{lastUpdateErrorAt ? ` · ${lastUpdateErrorAt}` : ''}</p>
            <p className="mt-1 break-all opacity-90">{info.lastUpdateError}</p>
          </div>
        )}

        <div
          className="min-h-0 rounded-xl px-3 py-2 max-h-80 overflow-y-auto"
          style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
        >
          <div className="mb-1 flex items-center justify-end gap-1">
            {skillPath && (
              <button
                type="button"
                onClick={() => shell.OpenPath(skillPath)}
                title={t('skillCard.openDir')}
                className="rounded p-1 transition-colors"
                style={{ color: 'var(--text-muted)' }}
              >
                <FolderOpenDot size={13} />
              </button>
            )}
            <button
              type="button"
              onClick={() => { void handleCopy() }}
              title={t('skillCard.copy')}
              className="rounded p-1 transition-colors"
              style={{ color: copied ? 'var(--color-success)' : 'var(--text-muted)' }}
            >
              {copied ? <Check size={13} /> : <Copy size={13} />}
            </button>
          </div>
          {loading
            ? <p className="text-xs opacity-60">{t('common.loading')}</p>
            : content
              ? <pre className="text-[11px] whitespace-pre-wrap break-all" style={{ color: 'var(--text-secondary)' }}>{content}</pre>
              : <p className="text-xs opacity-60">{t('common.emptyContent')}</p>}
        </div>

        <GlassDialogFooter>
          <GlassDialogClose onClick={requestClose}>{t('common.close')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={() => onManage(skill)}>
            {t('common.manageInstall')}
          </GlassDialogClose>
        </GlassDialogFooter>
        </div>
        )}
      </GlassDialogContent>
    </GlassDialog>
  )
}

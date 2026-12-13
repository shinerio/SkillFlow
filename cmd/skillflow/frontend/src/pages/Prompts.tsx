import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Check, Copy, Download, FileText, Plus, Trash2, Upload } from 'lucide-react'
import { GlassButton, GlassButtonGroup, GlassButtonGroupItem } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { toast } from '@/components/liquid-glass/glass-toast'
import { shell } from '../lib/shell'
import PromptEditorDialog, { type PromptDraft } from '../components/PromptEditorDialog'
import PromptParametersDialog from '../components/PromptParametersDialog'
import PromptCategoryPanel from '../components/PromptCategoryPanel'
import ConflictDialog from '../components/ConflictDialog'
import SkillListControls from '../components/SkillListControls'
import { useLanguage } from '../contexts/LanguageContext'
import { copyTextToClipboard } from '../lib/clipboard'
import { applyPromptImportDecision } from '../lib/promptImportConflicts'
import { buildPromptExportActions, canExportPromptSelection, listPromptExportCandidates, resolvePromptExportNames, type PromptExportMode } from '../lib/promptExport'
import { buildPromptLinksMarkdown, normalizePromptImageURLs, type PromptWebLink } from '../lib/promptRichContent'
import { extractPromptParameters, fillPromptParameters, type PromptParameter } from '../lib/promptParameters'
import { SkillSortOrder } from '../lib/skillList'
import { matchesKeywordExpression } from '../lib/search'
import { readListCache, loadListData } from '../lib/listDataCache'
import {
  CancelImportPrompts,
  CompleteImportPrompts,
  CreatePrompt,
  DeletePrompt,
  ListPromptCategories,
  ListPrompts,
  MovePromptCategory,
  UpdatePrompt,
} from '../lib/backend'

type PromptItem = {
  name: string
  description: string
  category: string
  path: string
  filePath: string
  content: string
  imageURLs?: string[]
  webLinks?: PromptWebLink[]
  createdAt?: string
  updatedAt?: string
}

type ImportPromptItem = {
  name: string
  description?: string
  category: string
  content: string
  imageURLs?: string[]
  webLinks?: PromptWebLink[]
}

const defaultCategoryName = 'Default'
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

function createEmptyDraft(category = defaultCategoryName): PromptDraft {
  return {
    name: '',
    description: '',
    category,
    content: '',
    imageURLs: [],
    webLinks: [],
  }
}

function getPromptPreview(content: string) {
  const normalized = content.replace(/\r\n/g, '\n').trim()
  if (!normalized) return { preview: '', truncated: false }
  const compact = normalized.replace(/\s+/g, ' ')
  if (compact.length <= 88) return { preview: compact, truncated: false }
  return {
    preview: `${compact.slice(0, 88).trimEnd()}…`,
    truncated: true,
  }
}

type PromptsListData = {
  prompts: PromptItem[]
  categories: string[]
}

const PROMPTS_LIST_CACHE_KEY = 'prompts.list'

export default function Prompts() {
  const { t } = useLanguage()
  const cachedList = readListCache<PromptsListData>(PROMPTS_LIST_CACHE_KEY)
  const [prompts, setPrompts] = useState<PromptItem[]>(cachedList?.prompts ?? [])
  const [categories, setCategories] = useState<string[]>(cachedList?.categories ?? [])
  const [selectedCat, setSelectedCat] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [loading, setLoading] = useState(!cachedList)
  const [loadError, setLoadError] = useState('')
  const [saving, setSaving] = useState(false)
  const [importing, setImporting] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [exportBarOpen, setExportBarOpen] = useState(false)
  const [exportMode, setExportMode] = useState<PromptExportMode>('all')
  const [selectedExportNames, setSelectedExportNames] = useState<Set<string>>(new Set())
  const [importSessionID, setImportSessionID] = useState('')
  const [importConflicts, setImportConflicts] = useState<ImportPromptItem[]>([])
  const [importOverwriteNames, setImportOverwriteNames] = useState<string[]>([])
  const [importApplyToRemaining, setImportApplyToRemaining] = useState(false)
  const [editorOpen, setEditorOpen] = useState(false)
  const [editorMode, setEditorMode] = useState<'create' | 'edit'>('create')
  const [draft, setDraft] = useState<PromptDraft>(createEmptyDraft())
  const [deleteTarget, setDeleteTarget] = useState<PromptItem | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [copiedName, setCopiedName] = useState<string | null>(null)
  const [parameterItem, setParameterItem] = useState<PromptItem | null>(null)
  const [draggingPromptName, setDraggingPromptName] = useState<string | null>(null)
  const [categoryDragActive, setCategoryDragActive] = useState(false)
  const noticeToastID = useRef<string | null>(null)

  const dismissNotice = useCallback(() => {
    if (noticeToastID.current) {
      toast.dismiss(noticeToastID.current)
      noticeToastID.current = null
    }
  }, [])

  const showNotice = useCallback((tone: 'success' | 'error', message: string) => {
    dismissNotice()
    if (tone === 'success') {
      toast.success(message)
    } else {
      toast.error(message)
    }
  }, [dismissNotice])

  const load = async (options?: { silent?: boolean }) => {
    if (!options?.silent) setLoading(true)
    try {
      const { data, stale } = await loadListData(PROMPTS_LIST_CACHE_KEY, async () => {
        const [promptItems, promptCategories] = await Promise.all([ListPrompts(), ListPromptCategories()])
        return {
          prompts: (promptItems ?? []) as PromptItem[],
          categories: Array.from(new Set([defaultCategoryName, ...((promptCategories ?? []) as string[])])),
        }
      })
      if (!stale) {
        setPrompts(data.prompts)
        setCategories(data.categories)
        setSelectedCat(current => current && !data.categories.includes(current) ? null : current)
        setLoadError('')
      }
    } catch (e: any) {
      setLoadError(String(e?.message ?? e ?? ''))
    } finally {
      if (!options?.silent) setLoading(false)
    }
  }

  useEffect(() => {
    load(cachedList ? { silent: true } : undefined)
    // cachedList is read once at mount to pick silent vs. full load
  }, [])

  const sortPromptItems = (items: PromptItem[]) => [...items].sort((left, right) => {
    const result = collator.compare(left.name.trim(), right.name.trim())
    return sortOrder === 'asc' ? result : -result
  })

  const filteredPrompts = useMemo(() => {
    const items = prompts.filter((item) => selectedCat === null || item.category === selectedCat)
    const searched = search.trim()
      ? items.filter((item) => matchesKeywordExpression(search, [
        item.name,
        item.description,
        item.content,
        (item.webLinks ?? []).map(link => `${link.label} ${link.url}`).join('\n'),
      ].join('\n')))
      : items
    return sortPromptItems(searched)
  }, [prompts, search, selectedCat, sortOrder])

  const exportScopePrompts = useMemo(() => sortPromptItems(listPromptExportCandidates(prompts, selectedCat)), [prompts, selectedCat, sortOrder])

  const exportActions = useMemo(() => buildPromptExportActions(selectedCat, {
    all: t('category.all'),
    selected: t('prompts.exportSpecified'),
  }), [selectedCat, t])

  const promptCounts = useMemo(() => prompts.reduce<Record<string, number>>((counts, item) => {
    counts[item.category] = (counts[item.category] ?? 0) + 1
    return counts
  }, {}), [prompts])

  useEffect(() => {
    setSelectedExportNames((current) => {
      if (current.size === 0) return current
      const next = new Set(exportScopePrompts.filter((item) => current.has(item.name)).map((item) => item.name))
      return next.size === current.size ? current : next
    })
  }, [exportScopePrompts])

  const formatPromptError = (message: unknown) => {
    const raw = String((message as any)?.message ?? message ?? '').trim()
    if (!raw) return t('common.confirm')
    if (raw.includes('prompt content is empty')) return t('prompts.emptyContentError')
    if (raw.includes('prompt not found')) return t('prompts.notFoundError')
    if (raw.includes('prompt already exists')) return t('prompts.duplicateNameError')
    if (raw.includes('invalid prompt name')) return t('prompts.invalidNameError')
    if (raw.includes('prompt has too many image urls')) return t('prompts.tooManyImagesError')
    if (raw.includes('prompt image url is invalid')) return t('prompts.invalidImageError')
    if (raw.includes('prompt web link is invalid')) return t('prompts.invalidWebLinkError')
    return raw
  }

  const openCreateDialog = () => {
    setSaveError('')
    setEditorMode('create')
    setDraft(createEmptyDraft(selectedCat ?? defaultCategoryName))
    setEditorOpen(true)
  }

  const openEditDialog = (item: PromptItem) => {
    setSaveError('')
    setEditorMode('edit')
    setDraft({
      originalName: item.name,
      name: item.name,
      description: item.description ?? '',
      category: item.category || defaultCategoryName,
      content: item.content,
      imageURLs: item.imageURLs ?? [],
      webLinks: item.webLinks ?? [],
    })
    setEditorOpen(true)
  }

  const handleSave = async (nextDraft: PromptDraft) => {
    setSaving(true)
    setSaveError('')
    try {
      const imageURLs = normalizePromptImageURLs(nextDraft.imageURLs)
      const webLinksMarkdown = buildPromptLinksMarkdown(nextDraft.webLinks)
      if (editorMode === 'create') {
        await CreatePrompt(nextDraft.name, nextDraft.description, nextDraft.category, nextDraft.content, imageURLs, webLinksMarkdown)
      } else {
        await UpdatePrompt(nextDraft.originalName ?? nextDraft.name, nextDraft.name, nextDraft.description, nextDraft.category, nextDraft.content, imageURLs, webLinksMarkdown)
      }
      await load()
      setEditorOpen(false)
      setDraft(createEmptyDraft(selectedCat ?? defaultCategoryName))
    } catch (error) {
      setSaveError(formatPromptError(error))
    } finally {
      setSaving(false)
    }
  }

  const handleCopy = async (item: PromptItem) => {
    const parameters = extractPromptParameters(item.content)
    if (parameters.length > 0) {
      setParameterItem(item)
      return
    }
    await copyPrompt(item)
  }

  const copyPrompt = async (item: PromptItem) => {
    try {
      await copyTextToClipboard(item.content)
      setCopiedName(item.name)
      window.setTimeout(() => {
        setCopiedName(current => current === item.name ? null : current)
      }, 1800)
    } catch {
      setCopiedName(null)
    }
  }

  const handleParameterConfirm = async (values: Record<string, string>) => {
    if (!parameterItem) return
    const filled = fillPromptParameters(parameterItem.content, values)
    setParameterItem(null)
    try {
      await copyTextToClipboard(filled)
      setCopiedName(parameterItem.name)
      window.setTimeout(() => {
        setCopiedName(current => current === parameterItem.name ? null : current)
      }, 1800)
    } catch {
      setCopiedName(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await DeletePrompt(deleteTarget.name)
      await load()
      setDeleteTarget(null)
    } finally {
      setDeleting(false)
    }
  }

  const handleMoveCategory = async (name: string, category: string) => {
    await MovePromptCategory(name, category || defaultCategoryName)
    await load()
  }

  const handleImport = async () => {
    setImporting(true)
    dismissNotice()
    try {
      const result = await shell.PrepareImportPrompts()
      if (!result?.sessionId) {
        return
      }
      const conflicts = (result.conflicts ?? []) as ImportPromptItem[]
      if (conflicts.length === 0) {
        const count = await CompleteImportPrompts(result.sessionId, [])
        if (count > 0) {
          await load()
        }
        showNotice('success', t('prompts.importedN', { count }))
        return
      }
      setImportSessionID(result.sessionId)
      setImportConflicts(conflicts)
      setImportOverwriteNames([])
      setImportApplyToRemaining(false)
    } catch (error) {
      showNotice('error', formatPromptError(error))
    } finally {
      setImporting(false)
    }
  }

  const handleExport = async () => {
    dismissNotice()
    if (exportBarOpen) {
      closeExportBar()
      return
    }
    setExportBarOpen(true)
  }

  const closeExportBar = () => {
    setExportBarOpen(false)
    setExportMode('all')
    setSelectedExportNames(new Set())
  }

  const runExport = async (mode: PromptExportMode) => {
    if (!canExportPromptSelection(mode, selectedExportNames)) {
      showNotice('error', t('prompts.exportSelectAtLeastOne'))
      return
    }
    setExporting(true)
    dismissNotice()
    try {
      const names = resolvePromptExportNames(mode, prompts, selectedCat, selectedExportNames)
      const path = await shell.ExportPromptsByNames(mode === 'all' ? [] : names)
      if (path) {
        showNotice('success', t('prompts.exportedTo', { path }))
        closeExportBar()
      }
    } catch (error) {
      showNotice('error', formatPromptError(error))
    } finally {
      setExporting(false)
    }
  }

  const resetImportConflictState = () => {
    setImportSessionID('')
    setImportConflicts([])
    setImportOverwriteNames([])
    setImportApplyToRemaining(false)
  }

  const finalizeImport = async (sessionID: string, overwriteNames: string[]) => {
    setImporting(true)
    try {
      const count = await CompleteImportPrompts(sessionID, overwriteNames)
      if (count > 0) {
        await load()
      }
      showNotice('success', t('prompts.importedN', { count }))
      resetImportConflictState()
    } catch (error) {
      showNotice('error', formatPromptError(error))
    } finally {
      setImporting(false)
    }
  }

  const cancelImportConflictReview = async () => {
    const sessionID = importSessionID
    resetImportConflictState()
    if (!sessionID) {
      return
    }
    try {
      await CancelImportPrompts(sessionID)
    } catch (error) {
      showNotice('error', formatPromptError(error))
    }
  }

  const handleImportConflictDecision = async (decision: 'skip' | 'overwrite') => {
    if (!importSessionID) return
    const next = applyPromptImportDecision(importConflicts, importOverwriteNames, decision, importApplyToRemaining)
    if (next.remainingConflicts.length === 0) {
      await finalizeImport(importSessionID, next.overwriteNames)
      return
    }
    setImportOverwriteNames(next.overwriteNames)
    setImportConflicts(next.remainingConflicts)
    setImportApplyToRemaining(false)
  }

  const parameterParameters = useMemo<PromptParameter[]>(
    () => (parameterItem ? extractPromptParameters(parameterItem.content) : []),
    [parameterItem],
  )

  return (
    <div className="flex h-full overflow-hidden">
      <PromptCategoryPanel
        categories={categories}
        promptCounts={promptCounts}
        selected={selectedCat}
        draggingPromptName={draggingPromptName}
        onSelect={setSelectedCat}
        onCategoryDragStateChange={setCategoryDragActive}
        onDrop={handleMoveCategory}
        onRefresh={load}
      />

      <div className="flex-1 flex flex-col overflow-hidden">
        <div className="px-6 py-4 flex flex-col gap-4" style={{ borderBottom: '1px solid var(--border-base)' }}>
          <div className="flex items-center gap-3 flex-wrap">
            <h2 className="text-sm font-medium flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
              <FileText size={14} /> {t('prompts.title')}
            </h2>
            <div className="flex-1" />
            <GlassButton
              size="md"
              icon={<Upload />}
              iconPosition="start"
              onClick={handleImport}
              disabled={importing || exporting}
            >
              {importing ? t('prompts.importing') : t('prompts.import')}
            </GlassButton>
            <GlassButton
              size="md"
              icon={<Download />}
              iconPosition="start"
              onClick={handleExport}
              disabled={importing || exporting}
            >
              {exporting ? t('prompts.exporting') : t('prompts.export')}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              icon={<Plus />}
              iconPosition="start"
              onClick={openCreateDialog}
            >
              {t('prompts.add')}
            </GlassButton>
          </div>

          <SkillListControls
            search={search}
            onSearchChange={setSearch}
            sortOrder={sortOrder}
            onSortOrderChange={setSortOrder}
            placeholder={t('prompts.searchPlaceholder')}
            resultLabel={t('prompts.showingNPrompts', { count: filteredPrompts.length })}
          />

          {exportBarOpen && (
            <div className="rounded-2xl px-3 py-3 flex flex-col gap-3" style={{ border: '1px solid var(--border-base)', background: 'var(--bg-base)' }}>
              <div className="flex flex-wrap items-center gap-2">
                <GlassButtonGroup
                  aria-label={t('prompts.export')}
                  disabled={exporting}
                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                >
                  {exportActions.map((action) => (
                    <GlassButtonGroupItem
                      key={action.key}
                      onClick={() => {
                        if (action.key === 'selected') {
                          setExportMode('selected')
                          return
                        }
                        void runExport(action.key)
                      }}
                      className={exportMode === action.key ? 'font-semibold text-[var(--text-primary)]' : ''}
                    >
                      {action.label}
                    </GlassButtonGroupItem>
                  ))}
                </GlassButtonGroup>
                <div className="flex-1" />
                <GlassButton
                  size="md"
                  material="tinted"
                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                  onClick={closeExportBar}
                  disabled={exporting}
                >
                  {t('common.cancel')}
                </GlassButton>
              </div>

              {exportMode === 'selected' && (
                <>
                  <div className="text-sm" style={{ color: 'var(--text-secondary)' }}>
                    {t('prompts.exportSelectedCount', { count: selectedExportNames.size })}
                  </div>
                  <div className="max-h-44 overflow-y-auto rounded-xl" style={{ border: '1px solid var(--border-base)' }}>
                    {exportScopePrompts.map((item) => {
                      const checked = selectedExportNames.has(item.name)
                      return (
                        <label
                          key={item.name}
                          className="flex items-center gap-3 px-3 py-2 text-sm cursor-pointer"
                          style={{ color: 'var(--text-primary)', borderBottom: '1px solid var(--border-base)' }}
                        >
                          <Checkbox
                            size="sm"
                            label=""
                            checked={checked}
                            onChange={(nextChecked) => {
                              const next = new Set(selectedExportNames)
                              if (nextChecked) next.add(item.name)
                              else next.delete(item.name)
                              setSelectedExportNames(next)
                            }}
                          />
                          <span className="min-w-0 flex-1 truncate">{item.name}</span>
                          <span className="shrink-0 text-[11px]" style={{ color: 'var(--text-muted)' }}>{item.category}</span>
                        </label>
                      )
                    })}
                  </div>
                  <div className="flex items-center justify-end gap-2">
                    <GlassButton
                      size="md"
                      material="tinted"
                      className="bg-[var(--btn-primary-bg)] text-white"
                      onClick={() => runExport('selected')}
                      disabled={exporting || !canExportPromptSelection('selected', selectedExportNames)}
                    >
                      {exporting ? t('prompts.exporting') : t('prompts.export')}
                    </GlassButton>
                  </div>
                </>
              )}
            </div>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-6">
          {loadError && prompts.length === 0 && !loading ? (
            <div className="flex flex-col items-center justify-center h-48 gap-3" style={{ color: 'var(--text-muted)' }}>
              <p className="text-sm">{t('common.loadFailed')}{loadError ? `: ${loadError}` : ''}</p>
              <GlassButton size="sm" onClick={() => { void load() }}>{t('common.retry')}</GlassButton>
            </div>
          ) : loading ? (
            <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>
          ) : filteredPrompts.length === 0 ? (
            <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
              <FileText size={32} className="mb-2 opacity-30" />
              <p className="text-sm">{prompts.length === 0 ? t('prompts.emptyTitle') : t('prompts.noMatch')}</p>
            </div>
          ) : (
            <div className="grid gap-4 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
              {filteredPrompts.map((item) => (
                <PromptCard
                  key={item.name}
                  item={item}
                  copied={copiedName === item.name}
                  dragging={draggingPromptName === item.name}
                  dropTargetActive={draggingPromptName === item.name && categoryDragActive}
                  onDragStateChange={(dragging) => {
                    setDraggingPromptName(dragging ? item.name : null)
                    if (!dragging) setCategoryDragActive(false)
                  }}
                  onOpen={() => openEditDialog(item)}
                  onCopy={() => handleCopy(item)}
                  onDelete={() => setDeleteTarget(item)}
                />
              ))}
            </div>
          )}
        </div>
      </div>

      <PromptEditorDialog
        open={editorOpen}
        mode={editorMode}
        draft={draft}
        categories={categories}
        saving={saving}
        error={saveError}
        onClose={() => {
          if (saving) return
          setEditorOpen(false)
          setSaveError('')
        }}
        onSave={handleSave}
      />

      <PromptParametersDialog
        open={parameterItem !== null}
        parameters={parameterParameters}
        onClose={() => setParameterItem(null)}
        onConfirm={handleParameterConfirm}
      />

      <GlassDialog
        open={deleteTarget !== null}
        dismissible={!deleting}
        onOpenChange={(open, details) => {
          if (open) return
          if (deleting) {
            details.cancel()
            return
          }
          setDeleteTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(26.25rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Trash2 style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('prompts.deleteConfirmTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('prompts.deleteConfirmDesc')}</GlassDialogDescription>
          {deleteTarget && (
            <div className="min-h-0 max-h-48 overflow-y-auto rounded-xl px-3 py-3 text-sm" style={{ background: 'var(--bg-base)', color: 'var(--text-primary)', border: '1px solid var(--border-base)' }}>
              <div className="font-medium mb-1">{deleteTarget.name}</div>
              {deleteTarget.description && (
                <div className="text-xs mb-2" style={{ color: 'var(--text-muted)' }}>{deleteTarget.description}</div>
              )}
              <div className="whitespace-pre-line">{getPromptPreview(deleteTarget.content).preview}</div>
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setDeleteTarget(null)} disabled={deleting}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" action={handleDelete} disabled={deleting}>
              {deleting ? t('common.delete') : t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      <ConflictDialog
        conflicts={importConflicts}
        onOverwrite={() => { void handleImportConflictDecision('overwrite') }}
        onSkip={() => { void handleImportConflictDecision('skip') }}
        onCancel={() => { void cancelImportConflictReview() }}
        onDone={resetImportConflictState}
        labelForConflict={(conflict) => conflict.name}
        applyToRemainingLabel={importConflicts.length > 1
          ? t('prompts.importConflictApplyToRemaining', { count: importConflicts.length - 1 })
          : undefined}
        applyToRemainingChecked={importApplyToRemaining}
        onApplyToRemainingChange={importConflicts.length > 1 ? setImportApplyToRemaining : undefined}
      />
    </div>
  )
}

type PromptCardProps = {
  item: PromptItem
  copied: boolean
  dragging: boolean
  dropTargetActive: boolean
  onDragStateChange: (dragging: boolean) => void
  onOpen: () => void
  onCopy: () => void
  onDelete: () => void
}

function PromptCard({ item, copied, dragging, dropTargetActive, onDragStateChange, onOpen, onCopy, onDelete }: PromptCardProps) {
  const { t } = useLanguage()
  const { preview, truncated } = getPromptPreview(item.content)
  const tooltipTitle = item.description ? `${item.name}
${item.description}` : item.name
  const stopActionPointer = (event: React.PointerEvent<HTMLButtonElement>) => {
    event.stopPropagation()
  }

  if (dragging && dropTargetActive) {
    return (
      <div className="relative min-h-[76px] rounded-xl border border-transparent bg-transparent">
        <div className="absolute inset-x-4 top-1/2 h-[2px] -translate-y-1/2 rounded-full" style={{ background: 'var(--accent-primary)', boxShadow: 'var(--glow-accent-sm)' }} />
      </div>
    )
  }

  return (
    <div
      draggable
      title={tooltipTitle}
      onDragStart={(event) => {
        event.dataTransfer.setData('text/plain', item.name)
        event.dataTransfer.setData('application/x-skillflow-prompt-name', item.name)
        event.dataTransfer.effectAllowed = 'move'
        onDragStateChange(true)
      }}
      onDragEnd={() => onDragStateChange(false)}
      onClick={onOpen}
      className={`card-base relative flex min-h-[118px] flex-col p-4 group cursor-grab ${dragging ? 'opacity-55 scale-[0.96]' : ''}`}
    >
      <button
        type="button"
        draggable={false}
        onPointerDown={stopActionPointer}
        onDragStart={(event) => event.preventDefault()}
        onClick={(event) => {
          event.stopPropagation()
          onCopy()
        }}
        title={copied ? t('prompts.copied') : t('prompts.copy')}
        className="absolute top-2 right-2 z-10 rounded p-1 opacity-0 transition-opacity group-hover:opacity-100"
        style={{ color: copied ? 'var(--color-success)' : 'var(--text-muted)' }}
      >
        {copied ? <Check size={12} /> : <Copy size={12} />}
      </button>

      <div className="min-w-0 pr-5">
        <p className="truncate text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{item.name}</p>
        {item.description ? (
          <p className="mt-1 truncate text-[11px]" style={{ color: 'var(--text-secondary)' }}>{item.description}</p>
        ) : (
          <div className="mt-1 h-[16px]" />
        )}

        {preview && (
          <p className="mt-3 line-clamp-2 text-[11px]" style={{ color: 'var(--text-muted)' }}>{preview}</p>
        )}
      </div>

      <div className="mt-auto flex min-w-0 items-center gap-2 pt-3">
        <span className="max-w-[96px] shrink-0 truncate rounded px-1.5 py-0.5 text-[10px]" style={{ color: 'var(--text-muted)', background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
          {item.category}
        </span>
        {truncated && (
          <span className="truncate text-[11px]" style={{ color: 'var(--accent-primary)' }}>{t('prompts.viewMore')}</span>
        )}
        <button
          type="button"
          draggable={false}
          onPointerDown={stopActionPointer}
          onDragStart={(event) => event.preventDefault()}
          onClick={(event) => {
            event.stopPropagation()
            onDelete()
          }}
          title={t('common.delete')}
          className="ml-auto rounded p-1 opacity-0 transition-opacity group-hover:opacity-100"
          style={{ color: 'var(--color-error)' }}
        >
          <Trash2 size={12} />
        </button>
      </div>
    </div>
  )
}

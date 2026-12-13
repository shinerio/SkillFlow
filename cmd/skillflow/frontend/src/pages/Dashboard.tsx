import { useEffect, useRef, useState, useCallback, useMemo } from 'react'
import { isWeb, register, shell } from '../lib/shell'
import { pickFiles, uploadFiles } from '../lib/upload'
import CategoryPanel from '../components/CategoryPanel'
import SkillCard from '../components/SkillCard'
import SkillTooltip from '../components/SkillTooltip'
import SkillDetailDialog from '../components/SkillDetailDialog'
import SkillInstallDialog from '../components/SkillInstallDialog'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogIcon,
  GlassDialogTitle,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogClose,
} from '@/components/liquid-glass/glass-dialog'
import { FolderOpen, Trash2, CheckSquare, X } from 'lucide-react'
import SkillListControls from '../components/SkillListControls'
import { getListLoadState } from '../lib/listLoadState'
import { readListCache, loadListData } from '../lib/listDataCache'
import { SkillSortOrder, filterAndSortSkills } from '../lib/skillList'
import { listDashboardToolbarActionKeys } from '../lib/dashboardSkillSettings'
import { useLanguage } from '../contexts/LanguageContext'
import { useSkillStatusVisibility } from '../contexts/SkillStatusVisibilityContext'
import { subscribeToEvents } from '../lib/wailsEvents'
import { normalizeSkillInstallMode, summarizeDeleteImpact, type SkillInstallMode } from '../lib/skillInstall'
import {
  createSkillUpdateAggregator,
  createUpdateFailureDeduper,
  parseSkillUpdatedPayload,
  parseSkillUpdateFailedPayload,
} from '../lib/skillUpdateNotice'
import {
  ListSkills, ListCategories, MoveSkillCategory,
  DeleteSkills, ImportLocal,
  GetSkillMeta, GetConfig,
} from '../lib/backend'

type UpdateFailure = { skillId: string; name: string; reason: string }

type DashboardListData = {
  skills: any[]
  categories: string[]
  installMode: SkillInstallMode
}

const DASHBOARD_LIST_CACHE_KEY = 'dashboard.list'

export default function Dashboard() {
  const { t } = useLanguage()
  const visibility = useSkillStatusVisibility('mySkills')
  // Re-entering the tab renders the last successful payload instantly and
  // revalidates silently, instead of flashing a loading placeholder.
  const cachedList = readListCache<DashboardListData>(DASHBOARD_LIST_CACHE_KEY)
  const [skills, setSkills] = useState<any[]>(cachedList?.skills ?? [])
  const [categories, setCategories] = useState<string[]>(cachedList?.categories ?? [])
  const [selectedCat, setSelectedCat] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [dragOver, setDragOver] = useState(false)
  const [draggingSkillID, setDraggingSkillID] = useState<string | null>(null)
  const [categoryDragActive, setCategoryDragActive] = useState(false)
  const [selectMode, setSelectMode] = useState(false)
  const [selectedIDs, setSelectedIDs] = useState<Set<string>>(new Set())
  const [installMode, setInstallMode] = useState<SkillInstallMode>(cachedList?.installMode ?? 'symlink')
  const [loading, setLoading] = useState(!cachedList)
  const [loadError, setLoadError] = useState('')

  const [detailSkill, setDetailSkill] = useState<any | null>(null)
  const [installSkill, setInstallSkill] = useState<any | null>(null)
  const [deleteConfirmIDs, setDeleteConfirmIDs] = useState<string[] | null>(null)
  const [deleting, setDeleting] = useState(false)
  const deleteImpact = useMemo(
    () => summarizeDeleteImpact(skills, deleteConfirmIDs ?? []),
    [skills, deleteConfirmIDs],
  )

  // Forced-update notifications: skills.updated is debounced into one reload +
  // one aggregated strip; failures dedupe by skillId + reason until the skill
  // updates successfully again.
  const [autoUpdateStrip, setAutoUpdateStrip] = useState<{ count: number; backedUp: number } | null>(null)
  const [updateFailures, setUpdateFailures] = useState<UpdateFailure[]>([])
  const failureDeduper = useRef(createUpdateFailureDeduper())

  // Hover tooltip state
  const [hoveredSkill, setHoveredSkill] = useState<{ skill: any; rect: DOMRect } | null>(null)
  const [hoveredMeta, setHoveredMeta] = useState<any | null>(null)
  const hoverTimer = useRef<ReturnType<typeof setTimeout> | null>(null)

  const load = useCallback(async (options?: { silent?: boolean }) => {
    if (!options?.silent) setLoading(true)
    try {
      const { data, stale } = await loadListData(DASHBOARD_LIST_CACHE_KEY, async () => {
        const [s, c, cfg] = await Promise.all([ListSkills(), ListCategories(), GetConfig()])
        return {
          skills: s ?? [],
          categories: c ?? [],
          installMode: normalizeSkillInstallMode(cfg?.skillInstallMode),
        }
      })
      if (!stale) {
        setSkills(data.skills)
        setCategories(data.categories)
        setInstallMode(data.installMode)
        setLoadError('')
      }
    } catch (e: any) {
      // Keep any cached data visible; surface the failure so the empty
      // state is not mistaken for "no skills installed".
      setLoadError(String(e?.message ?? e ?? ''))
    } finally {
      if (!options?.silent) setLoading(false)
    }
  }, [])

  useEffect(() => {
    load(cachedList ? { silent: true } : undefined)
    // cachedList is read once at mount to pick silent vs. full load
  }, [load])

  useEffect(() => {
    const aggregator = createSkillUpdateAggregator({
      onFlush: summary => {
        setAutoUpdateStrip({ count: summary.count, backedUp: summary.backedUpCount })
        void load({ silent: true })
      },
    })
    const unsubscribe = subscribeToEvents(register, [
      ['skills.updated', (raw: unknown) => {
        const payload = parseSkillUpdatedPayload(raw)
        if (!payload) return
        failureDeduper.current.clearSkill(payload.skillId)
        setUpdateFailures(prev => prev.filter(failure => failure.skillId !== payload.skillId))
        aggregator.push(payload)
      }],
      ['skills.update_failed', (raw: unknown) => {
        const payload = parseSkillUpdateFailedPayload(raw)
        if (!payload) return
        if (!failureDeduper.current.shouldNotify(payload.skillId, payload.reason)) return
        setUpdateFailures(prev => [...prev, {
          skillId: payload.skillId,
          name: payload.skillName || payload.skillId,
          reason: payload.reason,
        }])
      }],
    ])
    return () => {
      unsubscribe()
      aggregator.dispose()
    }
  }, [load])

  const filtered = useMemo(
    () => filterAndSortSkills(
      skills.filter(sk => selectedCat === null || sk.category === selectedCat),
      search,
      sortOrder,
      sk => sk.name ?? '',
    ),
    [skills, selectedCat, search, sortOrder],
  )
  const listState = getListLoadState({ isLoading: loading, itemCount: filtered.length })

  const skillCounts = skills.reduce((acc, sk) => {
    const category = sk.category || 'Default'
    acc[category] = (acc[category] ?? 0) + 1
    return acc
  }, {} as Record<string, number>)

  const handleDrop = async (skillId: string, category: string) => {
    await MoveSkillCategory(skillId, category)
    setDraggingSkillID(null)
    setCategoryDragActive(false)
    load()
  }

  const isFileDrag = (e: React.DragEvent) => e.dataTransfer.types.includes('Files')

  const handleWindowDragOver = (e: React.DragEvent) => {
    if (!isFileDrag(e)) return
    e.preventDefault()
    setDragOver(true)
  }
  const handleWindowDragLeave = (e: React.DragEvent) => {
    if (!isFileDrag(e)) return
    setDragOver(false)
  }
  const handleWindowDrop = async (e: React.DragEvent) => {
    if (!isFileDrag(e)) return
    e.preventDefault()
    setDragOver(false)
    const items = Array.from(e.dataTransfer.items)
    for (const item of items) {
      const entry = item.webkitGetAsEntry?.()
      if (entry?.isDirectory) {
        const file = item.getAsFile()
        if (file) {
          // @ts-ignore — Wails provides .path on File objects
          await ImportLocal(file.path ?? file.name, selectedCat ?? '')
          load()
        }
      }
    }
  }

  const handleImportButton = async (): Promise<void> => {
    const dir = await shell.OpenFolderDialog('')
    if (dir) { await ImportLocal(dir, selectedCat ?? ''); load() }
  }

  const handleUploadFolder = async (): Promise<void> => {
    const files = await pickFiles({ directory: true })
    if (!files.length) return
    setLoading(true)
    try {
      const uploaded = await uploadFiles('directory', files)
      if (!uploaded.dir) return
      await ImportLocal(uploaded.dir, selectedCat ?? '')
      await shell.CleanupUploadDir(uploaded.uploadID)
      load()
    } finally {
      setLoading(false)
    }
  }

  const clearHover = () => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    setHoveredSkill(null)
    setHoveredMeta(null)
  }

  const toggleSelectMode = () => {
    setSelectMode(prev => !prev)
    setSelectedIDs(new Set())
    clearHover()
  }

  const toggleSelectID = (id: string) => {
    setSelectedIDs(prev => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const toggleSelectAll = () => {
    const filteredIDs = filtered.map(sk => sk.id)
    setSelectedIDs(prev => {
      const next = new Set(prev)
      if (filteredIDs.every(id => next.has(id))) {
        filteredIDs.forEach(id => next.delete(id))
      } else {
        filteredIDs.forEach(id => next.add(id))
      }
      return next
    })
  }

  const handleBatchDelete = () => {
    if (selectedIDs.size === 0) return
    setDeleteConfirmIDs(Array.from(selectedIDs))
  }

  const handleConfirmDelete = async () => {
    if (!deleteConfirmIDs || deleteConfirmIDs.length === 0 || deleting) return
    setDeleting(true)
    try {
      await DeleteSkills(deleteConfirmIDs)
      setSelectedIDs(new Set())
      setSelectMode(false)
      setDeleteConfirmIDs(null)
      load()
    } finally {
      setDeleting(false)
    }
  }

  useEffect(() => {
    if (!selectMode) return
    const visibleIDs = new Set(filtered.map(sk => sk.id))
    setSelectedIDs(prev => {
      const next = new Set([...prev].filter(id => visibleIDs.has(id)))
      return next.size === prev.size ? prev : next
    })
  }, [filtered, selectMode])

  const allSelected = filtered.length > 0 && filtered.every(sk => selectedIDs.has(sk.id))

  const toolbarButtons = listDashboardToolbarActionKeys().map((key) => {
    if (key === 'batchDelete') {
      return {
        key,
        icon: <CheckSquare />,
        label: t('dashboard.batchDelete'),
        onClick: toggleSelectMode,
      }
    }
    return {
      key,
      icon: <FolderOpen />,
      label: t('dashboard.import'),
      onClick: handleImportButton,
    }
  })

  const handleHoverStart = (sk: any, rect: DOMRect) => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    hoverTimer.current = setTimeout(async () => {
      setHoveredSkill({
        skill: {
          Name: sk.name,
          Category: sk.category,
          Source: sk.source,
          SourceSHA: sk.sourceSha,
          InstalledAt: sk.installedAt,
        },
        rect,
      })
      setHoveredMeta(null)
      const meta = await GetSkillMeta(sk.id)
      setHoveredMeta(meta)
    }, 300)
  }

  const handleHoverEnd = () => {
    clearHover()
  }

  return (
    <div
      className={`flex h-full relative ${dragOver ? 'ring-2 ring-inset' : ''}`}
      style={dragOver ? { '--tw-ring-color': 'var(--accent-primary)' } as any : {}}
      onDragOver={handleWindowDragOver}
      onDragLeave={handleWindowDragLeave}
      onDrop={handleWindowDrop}
    >
      {dragOver && (
        <div className="absolute inset-0 flex items-center justify-center z-40 pointer-events-none"
          style={{ background: 'var(--active-surface)', backdropFilter: 'blur(6px)' }}>
          <p className="text-lg font-medium" style={{ color: 'var(--active-text)' }}>{t('dashboard.dropToImport')}</p>
        </div>
      )}

      <CategoryPanel
        categories={categories}
        skillCounts={skillCounts}
        selected={selectedCat}
        draggingSkillId={draggingSkillID}
        onSelect={setSelectedCat}
        onCategoryDragStateChange={setCategoryDragActive}
        onDrop={handleDrop}
        onRefresh={load}
      />

      <div className="flex-1 flex flex-col overflow-hidden">
        {/* Toolbar */}
        <div
          className="flex flex-wrap items-start gap-3 px-6 py-4"
          style={{ borderBottom: '1px solid var(--border-base)' }}
        >
          <SkillListControls
            search={search}
            onSearchChange={setSearch}
            sortOrder={sortOrder}
            onSortOrderChange={setSortOrder}
            placeholder={t('dashboard.searchPlaceholder')}
            resultLabel={t('common.showingNSkills', { count: filtered.length })}
          />

          {isWeb && (
            <GlassButton
              size="md"
              icon={<FolderOpen />}
              iconPosition="start"
              onClick={() => { void handleUploadFolder() }}
              title={t('web.upload.directory')}
            >
              {t('web.upload.directory')}
            </GlassButton>
          )}

          {selectMode ? (
            <div className="flex flex-wrap items-center gap-2 min-w-0">
              <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={toggleSelectAll}>
                {allSelected ? t('common.deselectAll') : t('common.selectAll')}
              </GlassButton>
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--color-error)] text-white"
                icon={<Trash2 />}
                iconPosition="start"
                onClick={handleBatchDelete}
                disabled={selectedIDs.size === 0}
              >
                {t('common.delete')} {selectedIDs.size > 0 ? `(${selectedIDs.size})` : ''}
              </GlassButton>
              <GlassButton size="md" onClick={toggleSelectMode}>
                {t('common.cancel')}
              </GlassButton>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2 min-w-0">
              {toolbarButtons.map(btn => (
                <GlassButton
                  key={btn.key}
                  size="md"
                  icon={btn.icon}
                  iconPosition="start"
                  onClick={btn.onClick}
                >
                  {btn.label}
                </GlassButton>
              ))}
            </div>
          )}
        </div>

        {/* Auto-update status strips */}
        {(autoUpdateStrip || updateFailures.length > 0) && (
          <div className="px-6 py-3 flex flex-col gap-2" style={{ borderBottom: '1px solid var(--border-base)' }}>
            {autoUpdateStrip && (
              <div
                className="rounded-xl px-3 py-2 text-sm flex items-center gap-2"
                style={{ background: 'rgba(64, 181, 138, 0.12)', color: 'var(--color-success)', border: '1px solid rgba(64, 181, 138, 0.24)' }}
              >
                <span className="flex-1">
                  {autoUpdateStrip.backedUp > 0
                    ? t('dashboard.autoUpdatedWithBackupN', { count: autoUpdateStrip.count, backedUp: autoUpdateStrip.backedUp })
                    : t('dashboard.autoUpdatedN', { count: autoUpdateStrip.count })}
                </span>
                <button
                  type="button"
                  onClick={() => setAutoUpdateStrip(null)}
                  className="shrink-0 rounded p-0.5 opacity-70 hover:opacity-100"
                  title={t('common.close')}
                >
                  <X size={13} />
                </button>
              </div>
            )}
            {updateFailures.length > 0 && (
              <div
                className="rounded-xl px-3 py-2 text-sm flex items-start gap-2"
                style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}
              >
                <div className="flex-1 flex flex-col gap-1">
                  {updateFailures.map(failure => (
                    <p key={`${failure.skillId}|${failure.reason}`}>
                      {t('dashboard.autoUpdateFailed', { name: failure.name, reason: failure.reason })}
                    </p>
                  ))}
                </div>
                <button
                  type="button"
                  onClick={() => setUpdateFailures([])}
                  className="shrink-0 rounded p-0.5 opacity-70 hover:opacity-100"
                  title={t('common.close')}
                >
                  <X size={13} />
                </button>
              </div>
            )}
          </div>
        )}

        {/* Skills grid */}
        <div className="flex-1 overflow-y-auto p-6">
          {loadError && skills.length === 0 && !loading ? (
            <div className="flex flex-col items-center justify-center h-48 gap-3" style={{ color: 'var(--text-muted)' }}>
              <p className="text-sm">{t('common.loadFailed')}{loadError ? `: ${loadError}` : ''}</p>
              <GlassButton size="sm" onClick={() => { void load() }}>{t('common.retry')}</GlassButton>
            </div>
          ) : listState === 'loading' ? (
            <div className="flex items-center justify-center h-48 text-sm" style={{ color: 'var(--text-muted)' }}>
              {t('common.loading')}
            </div>
          ) : listState === 'empty' ? (
            <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
              <p className="text-sm">{t('dashboard.empty')}</p>
              <p className="text-xs mt-1">{t('dashboard.emptyHint')}</p>
            </div>
          ) : (
            /* Cards render directly in their visible state: an entry stagger
               interrupted during startup (page fade, StrictMode remount,
               background refresh) used to leave them stuck at opacity 0. */
            <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
              {filtered.map(sk => (
                <div key={sk.id}>
                  <SkillCard
                    skill={{
                      id: sk.id,
                      name: sk.name,
                      category: sk.category,
                      source: sk.source,
                      path: sk.path,
                      installedAgents: sk.installedAgents ?? [],
                    }}
                    showInstalledAgents={visibility.includes('installedAgents')}
                    categories={categories}
                    onOpen={() => { clearHover(); setDetailSkill(sk) }}
                    onManage={() => { clearHover(); setInstallSkill(sk) }}
                    onDelete={() => setDeleteConfirmIDs([sk.id])}
                    onMoveCategory={async cat => { await MoveSkillCategory(sk.id, cat); load() }}
                    dragging={draggingSkillID === sk.id}
                    dropTargetActive={draggingSkillID === sk.id && categoryDragActive}
                    onDragStateChange={(dragging) => {
                      setDraggingSkillID(dragging ? sk.id : null)
                      if (!dragging) setCategoryDragActive(false)
                    }}
                    selectMode={selectMode}
                    selected={selectedIDs.has(sk.id)}
                    onToggleSelect={() => toggleSelectID(sk.id)}
                    onHoverStart={rect => handleHoverStart(sk, rect)}
                    onHoverEnd={handleHoverEnd}
                  />
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {hoveredSkill && (
        <SkillTooltip
          skill={hoveredSkill.skill}
          meta={hoveredMeta}
          anchorRect={hoveredSkill.rect}
        />
      )}

      <SkillDetailDialog
        skill={detailSkill}
        onClose={() => setDetailSkill(null)}
        onManage={sk => { setDetailSkill(null); setInstallSkill(sk) }}
      />

      <SkillInstallDialog
        skill={installSkill}
        globalMode={installMode}
        resolveConflictSkill={skillId => {
          const conflict = skills.find(sk => sk.id === skillId)
          return conflict ? { name: conflict.name, category: conflict.category } : undefined
        }}
        onClose={() => setInstallSkill(null)}
        onSaved={() => { void load({ silent: true }) }}
      />

      <GlassDialog
        open={deleteConfirmIDs !== null}
        dismissible={!deleting}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!deleting) setDeleteConfirmIDs(null)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Trash2 style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('dashboard.deleteConfirm.title')}</GlassDialogTitle>
          <GlassDialogDescription>
            {t('dashboard.deleteConfirm.desc', { count: deleteImpact.skillCount })}
          </GlassDialogDescription>
          <div className="rounded-xl px-3 py-3 text-sm" style={{ background: 'var(--bg-base)', color: 'var(--text-primary)', border: '1px solid var(--border-base)' }}>
            {t('dashboard.deleteConfirm.impact', {
              links: deleteImpact.linkInstallCount,
              copies: deleteImpact.copyInstallCount,
            })}
          </div>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setDeleteConfirmIDs(null)} disabled={deleting}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleConfirmDelete()} disabled={deleting}>
              {deleting ? t('common.loading') : t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

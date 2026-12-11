import { useEffect, useRef, useState, useCallback, useMemo } from 'react'
import { motion } from 'framer-motion'
import { isWeb, register, shell } from '../lib/shell'
import { pickFiles, uploadFiles } from '../lib/upload'
import CategoryPanel from '../components/CategoryPanel'
import SkillCard from '../components/SkillCard'
import SkillTooltip from '../components/SkillTooltip'
import ConflictDialog from '../components/ConflictDialog'
import { GlassButton } from '@/components/liquid-glass'
import { Switch } from '@/components/liquid-glass/controls/Switch'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { toast } from '@/components/liquid-glass/glass-toast'
import { FolderOpen, RefreshCw, Trash2, CheckSquare, ArrowUpFromLine, FolderPlus } from 'lucide-react'
import {
  gridContainerVariants,
  cardVariants,
  shouldAnimateSkillCards,
  shouldAnimateSkillGridIntro,
} from '../lib/motionVariants'
import SkillListControls from '../components/SkillListControls'
import { getListLoadState } from '../lib/listLoadState'
import { SkillSortOrder, filterAndSortSkills } from '../lib/skillList'
import {
  createDashboardSkillEventSubscriptions,
  listDashboardToolbarActionKeys,
  readDashboardSkillSettings,
  toggleDashboardAutoPushAgent,
} from '../lib/dashboardSkillSettings'
import { useLanguage } from '../contexts/LanguageContext'
import { useSkillStatusVisibility } from '../contexts/SkillStatusVisibilityContext'
import { ToolIcon } from '../config/toolIcons'
import { subscribeToEvents } from '../lib/wailsEvents'
import {
  createDashboardManualPushState,
  toggleDashboardManualPushAgent,
  toggleDashboardManualPushSkill,
  toggleDashboardManualPushAllVisible,
  syncDashboardManualPushVisibleSelection,
  isDashboardManualPushReady,
} from '../lib/dashboardManualPushState'
import {
  ListSkills, ListCategories, MoveSkillCategory,
  DeleteSkill, DeleteSkills, ImportLocal, UpdateSkill, CheckUpdates,
  GetSkillMeta, GetConfig, SaveConfig,
  CheckMissingAgentPushDirs, PushToAgents, PushToAgentsForce,
} from '../lib/backend'

export default function Dashboard() {
  const { t } = useLanguage()
  const visibility = useSkillStatusVisibility('mySkills')
  const [skills, setSkills] = useState<any[]>([])
  const [categories, setCategories] = useState<string[]>([])
  const [selectedCat, setSelectedCat] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [dragOver, setDragOver] = useState(false)
  const [draggingSkillID, setDraggingSkillID] = useState<string | null>(null)
  const [categoryDragActive, setCategoryDragActive] = useState(false)
  const [selectMode, setSelectMode] = useState(false)
  const [selectedIDs, setSelectedIDs] = useState<Set<string>>(new Set())
  const [manualPushMode, setManualPushMode] = useState(false)
  const [manualPushState, setManualPushState] = useState(createDashboardManualPushState())
  const [agentOptions, setAgentOptions] = useState<any[]>([])
  const [autoPushAgents, setAutoPushAgents] = useState<Set<string>>(new Set())
  const [autoUpdateSkills, setAutoUpdateSkills] = useState(false)
  const [dashboardCfg, setDashboardCfg] = useState<any | null>(null)
  const [loading, setLoading] = useState(true)
  const [savingAutoPush, setSavingAutoPush] = useState(false)
  const [savingAutoUpdate, setSavingAutoUpdate] = useState(false)
  const [updatingSkillIDs, setUpdatingSkillIDs] = useState<Set<string>>(new Set())
  const [pushing, setPushing] = useState(false)
  const [pendingPush, setPendingPush] = useState(false)
  const [missingDirs, setMissingDirs] = useState<{ name: string; dir: string }[]>([])
  const [pushConflicts, setPushConflicts] = useState<any[]>([])

  // Hover tooltip state
  const [hoveredSkill, setHoveredSkill] = useState<{ skill: any; rect: DOMRect } | null>(null)
  const [hoveredMeta, setHoveredMeta] = useState<any | null>(null)
  const hoverTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const noticeToastID = useRef<string | null>(null)
  const hasRenderedSkillGrid = useRef(false)

  const dismissNotice = useCallback(() => {
    if (noticeToastID.current) {
      toast.dismiss(noticeToastID.current)
      noticeToastID.current = null
    }
  }, [])

  const showNotice = useCallback((tone: 'progress' | 'success' | 'error', message: string) => {
    dismissNotice()
    if (tone === 'progress') {
      noticeToastID.current = toast.loading(message)
    } else if (tone === 'success') {
      toast.success(message)
    } else {
      toast.error(message)
    }
  }, [dismissNotice])

  const syncDashboardConfigState = useCallback((cfg: any) => {
    const settings = readDashboardSkillSettings(cfg)
    setDashboardCfg(cfg)
    setAgentOptions((cfg?.agents ?? []).filter((agent: any) => agent.enabled))
    setAutoPushAgents(new Set(settings.autoPushAgents))
    setAutoUpdateSkills(settings.autoUpdateSkills)
  }, [])

  const load = useCallback(async (options?: { silent?: boolean }) => {
    if (!options?.silent) setLoading(true)
    try {
      const [s, c, cfg] = await Promise.all([ListSkills(), ListCategories(), GetConfig()])
      setSkills(s ?? [])
      setCategories(c ?? [])
      syncDashboardConfigState(cfg)
    } finally {
      if (!options?.silent) setLoading(false)
    }
  }, [syncDashboardConfigState])

  useEffect(() => {
    load()

    return subscribeToEvents(register, createDashboardSkillEventSubscriptions(load))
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
  const animateCards = shouldAnimateSkillCards(filtered.length)
  const animateGridIntro = shouldAnimateSkillGridIntro(filtered.length, hasRenderedSkillGrid.current)
  const savingDashboardSettings = savingAutoPush || savingAutoUpdate
  const manualPushReady = isDashboardManualPushReady(manualPushState)

  useEffect(() => {
    if (listState !== 'loading') {
      // Only play the staggered card intro on the first settled render.
      hasRenderedSkillGrid.current = true
    }
  }, [listState])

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

  const toggleSelectMode = () => {
    if (manualPushMode) {
      setManualPushMode(false)
      setManualPushState(createDashboardManualPushState())
      setMissingDirs([])
      setPendingPush(false)
      setPushConflicts([])
    }
    setSelectMode(prev => !prev)
    setSelectedIDs(new Set())
    clearHover()
  }

  const enterManualPushMode = () => {
    setSelectMode(false)
    setSelectedIDs(new Set())
    clearHover()
    setManualPushMode(true)
    setManualPushState(createDashboardManualPushState())
    setMissingDirs([])
    setPendingPush(false)
    setPushConflicts([])
  }

  const exitManualPushMode = () => {
    setManualPushMode(false)
    setManualPushState(createDashboardManualPushState())
    setMissingDirs([])
    setPendingPush(false)
    setPushConflicts([])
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

  const handleBatchDelete = async () => {
    if (selectedIDs.size === 0) return
    await DeleteSkills(Array.from(selectedIDs))
    setSelectedIDs(new Set())
    setSelectMode(false)
    load()
  }

  useEffect(() => {
    if (!selectMode) return
    const visibleIDs = new Set(filtered.map(sk => sk.id))
    setSelectedIDs(prev => {
      const next = new Set([...prev].filter(id => visibleIDs.has(id)))
      return next.size === prev.size ? prev : next
    })
  }, [filtered, selectMode])

  useEffect(() => {
    if (!manualPushMode) return
    const nextIDs = syncDashboardManualPushVisibleSelection(
      manualPushState.selectedSkillIDs,
      filtered.map(sk => sk.id),
    )
    const same = nextIDs.length === manualPushState.selectedSkillIDs.length
      && nextIDs.every((id, index) => id === manualPushState.selectedSkillIDs[index])
    if (same) return
    setManualPushState(prev => ({
      ...prev,
      selectedSkillIDs: nextIDs,
    }))
  }, [filtered, manualPushMode, manualPushState.selectedSkillIDs])

  const allSelected = filtered.length > 0 && filtered.every(sk => selectedIDs.has(sk.id))
  const allPushSelected = filtered.length > 0 && filtered.every(sk => manualPushState.selectedSkillIDs.includes(sk.id))

  const toolbarButtons = useMemo(() => listDashboardToolbarActionKeys()
    .filter(key => key !== 'autoUpdate')
    .map((key) => {
      switch (key) {
        case 'update':
          return {
            key,
            icon: <RefreshCw />,
            label: t('dashboard.update'),
            onClick: async (): Promise<void> => { await CheckUpdates(); load() },
          }
        case 'manualPush':
          return {
            key,
            icon: <ArrowUpFromLine />,
            label: t('dashboard.manualPush'),
            onClick: enterManualPushMode,
          }
        case 'batchDelete':
          return {
            key,
            icon: <CheckSquare />,
            label: t('dashboard.batchDelete'),
            onClick: toggleSelectMode,
          }
        case 'import':
          return {
            key,
            icon: <FolderOpen />,
            label: t('dashboard.import'),
            onClick: handleImportButton,
          }
        default:
          return null
      }
    })
    .filter((btn): btn is NonNullable<typeof btn> => btn !== null), [load, t])

  const finishManualPush = useCallback((message: string) => {
    exitManualPushMode()
    void load({ silent: true })
    showNotice('success', message)
  }, [load, showNotice])

  const doManualPush = useCallback(async () => {
    setPushing(true)
    showNotice('progress', t('dashboard.manualPushRunning', { count: manualPushState.selectedSkillIDs.length }))

    try {
      const conflicts = await PushToAgents(manualPushState.selectedSkillIDs, manualPushState.selectedAgents)
      if (conflicts && conflicts.length > 0) {
        setPushConflicts(conflicts)
        dismissNotice()
        return
      }
      finishManualPush(t('dashboard.manualPushSuccess', {
        count: manualPushState.selectedSkillIDs.length,
        agents: manualPushState.selectedAgents.length,
      }))
    } catch (error) {
      showNotice('error', t('dashboard.manualPushFailed', {
        msg: String(error instanceof Error ? error.message : error),
      }))
    } finally {
      setPushing(false)
    }
  }, [dismissNotice, finishManualPush, manualPushState.selectedAgents, manualPushState.selectedSkillIDs, showNotice, t])

  const startManualPush = async () => {
    if (!manualPushReady) return
    const missing = await CheckMissingAgentPushDirs(manualPushState.selectedAgents)
    if (missing && missing.length > 0) {
      setMissingDirs(missing as { name: string; dir: string }[])
      setPendingPush(true)
      return
    }
    await doManualPush()
  }

  const confirmMkdirAndPush = async () => {
    setMissingDirs([])
    setPendingPush(false)
    await doManualPush()
  }

  const toggleAutoPushAgent = async (name: string) => {
    if (!dashboardCfg || savingDashboardSettings) return

    const nextAgents = toggleDashboardAutoPushAgent(Array.from(autoPushAgents), name)

    const nextCfg = {
      ...dashboardCfg,
      autoPushAgents: nextAgents,
    }

    setAutoPushAgents(new Set(nextAgents))
    setDashboardCfg(nextCfg)
    setSavingAutoPush(true)

    try {
      await SaveConfig(nextCfg)
      await load()
    } catch (error) {
      console.error('Save auto push agents failed:', error)
      const latestCfg = await GetConfig()
      syncDashboardConfigState(latestCfg)
    } finally {
      setSavingAutoPush(false)
    }
  }

  const toggleAutoUpdateSetting = async () => {
    if (!dashboardCfg || savingDashboardSettings) return

    const nextAutoUpdateSkills = !autoUpdateSkills

    const nextCfg = {
      ...dashboardCfg,
      autoUpdateSkills: nextAutoUpdateSkills,
    }

    setAutoUpdateSkills(nextAutoUpdateSkills)
    setDashboardCfg(nextCfg)
    setSavingAutoUpdate(true)

    try {
      await SaveConfig(nextCfg)
      await load()
      showNotice('success', t(nextAutoUpdateSkills ? 'dashboard.autoUpdateEnabledNotice' : 'dashboard.autoUpdateDisabledNotice'))
    } catch (error) {
      console.error('Save auto update skills failed:', error)
      const latestCfg = await GetConfig()
      syncDashboardConfigState(latestCfg)
      showNotice('error', t('dashboard.autoUpdateToggleFailed', {
        msg: String(error instanceof Error ? error.message : error),
      }))
    } finally {
      setSavingAutoUpdate(false)
    }
  }

  const clearHover = () => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    setHoveredSkill(null)
    setHoveredMeta(null)
  }

  const handleHoverStart = (sk: any, rect: DOMRect) => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    hoverTimer.current = setTimeout(async () => {
      setHoveredSkill({
        skill: {
          Name: sk.name,
          Category: sk.category,
          Source: sk.source,
          SourceSHA: sk.sourceSha,
          LatestSHA: sk.latestSha,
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

  const handleSkillUpdate = async (sk: any) => {
    if (updatingSkillIDs.has(sk.id)) return

    setUpdatingSkillIDs(prev => {
      const next = new Set(prev)
      next.add(sk.id)
      return next
    })
    showNotice('progress', t('dashboard.skillUpdateRunning', { name: sk.name }))

    try {
      await UpdateSkill(sk.id)
      await load({ silent: true })
      showNotice('success', t('dashboard.skillUpdateSuccess', { name: sk.name }))
    } catch (error: any) {
      showNotice('error', t('dashboard.skillUpdateFailed', {
        name: sk.name,
        msg: String(error?.message ?? error ?? t('common.confirm')),
      }))
    } finally {
      setUpdatingSkillIDs(prev => {
        const next = new Set(prev)
        next.delete(sk.id)
        return next
      })
    }
  }

  const containerVariants = gridContainerVariants(filtered.length)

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
          ) : manualPushMode ? (
            <div className="flex flex-wrap items-center gap-2 min-w-0">
              <GlassButton
                size="md"
                icon={<CheckSquare />}
                iconPosition="start"
                onClick={() => setManualPushState(prev => ({
                  ...prev,
                  selectedSkillIDs: toggleDashboardManualPushAllVisible(prev.selectedSkillIDs, filtered.map(sk => sk.id)),
                }))}
              >
                {allPushSelected ? t('common.deselectAll') : t('common.selectAll')}
              </GlassButton>
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                icon={pushing ? <RefreshCw className="animate-spin" /> : <ArrowUpFromLine />}
                iconPosition="start"
                onClick={() => void startManualPush()}
                disabled={!manualPushReady || pushing}
              >
                {t('dashboard.manualPushStart', { count: manualPushState.selectedSkillIDs.length })}
              </GlassButton>
              <GlassButton size="md" onClick={exitManualPushMode}>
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
              <Switch
                size="sm"
                label={t('dashboard.autoUpdateTitle')}
                checked={autoUpdateSkills}
                disabled={savingDashboardSettings}
                onChange={() => { void toggleAutoUpdateSetting() }}
              />
            </div>
          )}
        </div>

        <div
          className="px-6 py-3 flex flex-col gap-3"
          style={{
            borderBottom: '1px solid var(--border-base)',
            background: 'linear-gradient(135deg, color-mix(in srgb, var(--accent-glow) 42%, transparent) 0%, color-mix(in srgb, var(--bg-elevated) 94%, transparent) 100%)',
          }}
        >
          <div className="flex flex-wrap items-center gap-3">
            {loading ? (
              <p className="text-sm flex-1" style={{ color: 'var(--text-muted)' }}>
                {t('common.loading')}
              </p>
            ) : agentOptions.length > 0 ? (
              <div className="flex flex-wrap items-center gap-2 min-w-0 flex-1">
                {agentOptions.map(agent => {
                  const active = manualPushMode
                    ? manualPushState.selectedAgents.includes(agent.name)
                    : autoPushAgents.has(agent.name)
                  const handleClick = manualPushMode
                    ? () => setManualPushState(prev => ({
                      ...prev,
                      selectedAgents: toggleDashboardManualPushAgent(prev.selectedAgents, agent.name),
                    }))
                    : () => void toggleAutoPushAgent(agent.name)
                  return (
                    <button
                      key={agent.name}
                      onClick={handleClick}
                      disabled={!manualPushMode && savingDashboardSettings}
                      className={`flex items-center gap-2 px-3 py-1.5 rounded-lg text-sm transition-all duration-200 disabled:opacity-60 disabled:cursor-not-allowed ${active ? 'font-semibold -translate-y-px' : ''}`}
                      style={active ? {
                        background: 'var(--active-surface)',
                        color: 'var(--active-text)',
                        border: '1px solid var(--active-border)',
                        boxShadow: 'var(--active-shadow)',
                      } : {
                        background: 'var(--bg-elevated)',
                        color: 'var(--text-secondary)',
                        border: '1px solid var(--border-base)',
                      }}
                    >
                      <ToolIcon name={agent.name} size={20} />
                      <span>{agent.name}</span>
                    </button>
                  )
                })}
                {!manualPushMode && savingAutoPush && (
                  <span className="text-xs whitespace-nowrap ml-1" style={{ color: 'var(--text-muted)' }}>
                    {t('common.saving')}
                  </span>
                )}
              </div>
            ) : (
              <p className="text-sm flex-1" style={{ color: 'var(--text-muted)' }}>
                {t('dashboard.autoPushEmpty')}
              </p>
            )}
            <div className="flex items-center gap-2 shrink-0 text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>
              <ArrowUpFromLine size={15} />
              {manualPushMode ? t('dashboard.manualPushTargets') : t('dashboard.autoPushTitle')}
            </div>
          </div>
          {manualPushMode && (
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
              {t('dashboard.manualPushHint', {
                skillCount: manualPushState.selectedSkillIDs.length,
                agentCount: manualPushState.selectedAgents.length,
              })}
            </p>
          )}
        </div>

        {/* Skills grid */}
        <div className="flex-1 overflow-y-auto p-6">
          {listState === 'loading' ? (
            <div className="flex items-center justify-center h-48 text-sm" style={{ color: 'var(--text-muted)' }}>
              {t('common.loading')}
            </div>
          ) : listState === 'empty' ? (
            <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
              <p className="text-sm">{t('dashboard.empty')}</p>
              <p className="text-xs mt-1">{t('dashboard.emptyHint')}</p>
            </div>
          ) : (
            <motion.div
              className="grid grid-cols-3 xl:grid-cols-4 gap-4"
              variants={containerVariants}
              initial={animateGridIntro ? 'initial' : false}
              animate="animate"
            >
              {filtered.map(sk => (
                <motion.div
                  key={sk.id}
                  variants={animateCards ? cardVariants : undefined}
                  initial={animateGridIntro ? 'initial' : false}
                >
                  <SkillCard
                    skill={{
                      id: sk.id,
                      name: sk.name,
                      category: sk.category,
                      source: sk.source,
                      hasUpdate: !!sk.updatable,
                      path: sk.path,
                      pushedAgents: sk.pushedAgents,
                    }}
                    showUpdatable={visibility.includes('updatable')}
                    showPushedAgents={visibility.includes('pushedAgents')}
                    categories={categories}
                    onDelete={async () => { await DeleteSkill(sk.id); load() }}
                    onUpdate={() => handleSkillUpdate(sk)}
                    onMoveCategory={async cat => { await MoveSkillCategory(sk.id, cat); load() }}
                    updating={updatingSkillIDs.has(sk.id)}
                    dragging={draggingSkillID === sk.id}
                    dropTargetActive={draggingSkillID === sk.id && categoryDragActive}
                    onDragStateChange={(dragging) => {
                      setDraggingSkillID(dragging ? sk.id : null)
                      if (!dragging) setCategoryDragActive(false)
                    }}
                    selectMode={selectMode || manualPushMode}
                    selected={selectMode ? selectedIDs.has(sk.id) : manualPushState.selectedSkillIDs.includes(sk.id)}
                    onToggleSelect={() => {
                      if (selectMode) {
                        toggleSelectID(sk.id)
                        return
                      }
                      if (manualPushMode) {
                        setManualPushState(prev => ({
                          ...prev,
                          selectedSkillIDs: toggleDashboardManualPushSkill(prev.selectedSkillIDs, sk.id),
                        }))
                      }
                    }}
                    onHoverStart={rect => handleHoverStart(sk, rect)}
                    onHoverEnd={handleHoverEnd}
                  />
                </motion.div>
              ))}
            </motion.div>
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

      <ConflictDialog
        conflicts={pushConflicts}
        labelForConflict={(conflict) => `${conflict.skillName} → ${conflict.agentName}`}
        onOverwrite={async (conflict) => {
          if (conflict.skillId) {
            await PushToAgentsForce([conflict.skillId], [conflict.agentName])
          }
          setPushConflicts(prev => prev.filter(item => !(item.skillId === conflict.skillId && item.agentName === conflict.agentName)))
        }}
        onSkip={(conflict) => setPushConflicts(prev => prev.filter(item => !(item.skillId === conflict.skillId && item.agentName === conflict.agentName)))}
        onDone={() => finishManualPush(t('dashboard.manualPushCompleted'))}
      />

      <GlassDialog open={pendingPush} onOpenChange={open => { if (!open) { setMissingDirs([]); setPendingPush(false) } }}>
        <GlassDialogContent>
          <GlassDialogIcon>
            <FolderPlus style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('syncPush.mkdirTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('syncPush.mkdirDesc')}</GlassDialogDescription>
          <ul className="min-h-0 space-y-1.5 max-h-40 overflow-y-auto">
            {missingDirs.map(dir => (
              <li
                key={dir.name}
                className="text-sm rounded-lg px-3 py-2"
                style={{ background: 'var(--bg-surface)' }}
              >
                <span className="font-medium">{dir.name}</span>
                <span className="text-xs block truncate opacity-60" title={dir.dir}>{dir.dir}</span>
              </li>
            ))}
          </ul>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setMissingDirs([]); setPendingPush(false) }}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" action={() => confirmMkdirAndPush()}>{t('syncPush.createAndPush')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

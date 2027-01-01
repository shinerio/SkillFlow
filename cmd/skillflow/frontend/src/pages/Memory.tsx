import { useCallback, useEffect, useRef, useState } from 'react'
import { Brain, CheckSquare, ExternalLink, Plus, RefreshCw, Search, Trash2, Upload, X } from 'lucide-react'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { GlassButton, GlassButtonGroup, GlassButtonGroupItem, GlassTabs } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { toast } from '@/components/liquid-glass/glass-toast'
import { shell } from '../lib/shell'
import { domain, main } from '../../wailsjs/go/models'
import { register } from '../lib/shell'
import { useLanguage } from '../contexts/LanguageContext'
import { AgentSyncPanel } from '../components/AgentSyncPanel'
import {
  collapseAgentSyncPanelOnScroll,
  createAgentSyncPanelState,
  syncAgentSyncPanelForBatchMode,
  toggleAgentSyncPanel,
} from '../lib/agentSyncPanelState'
import { buildModuleDeletePreview } from '../lib/memoryDeleteDialog'
import { createMemoryEventSubscriptions } from '../lib/memoryEventSubscriptions'
import { renderMemoryMarkdown } from '../lib/memoryMarkdown'
import {
  createMemoryBatchPushState,
  getMemoryAutoSyncMode,
  getMemoryPushConfigForAutoSyncMode,
  isMemoryBatchPushReady,
  toggleMemoryBatchAgent,
  toggleMemoryBatchModule,
} from '../lib/memoryPageState'
import {
  buildMemoryPushStatusEntries,
  getMemoryAgentLabel,
  getMemoryDrawerMetrics,
  getMemoryModuleStatus,
  getMemoryModuleStatusColor,
  type MemoryPushStatus,
} from '../lib/memoryUi'
import { buildRemoteTargetKey, isRemoteTargetKey } from '../lib/remoteHosts'
import { subscribeToEvents } from '../lib/wailsEvents'
import { readListCache, loadListData } from '../lib/listDataCache'
import {
  CreateModuleMemory,
  DeleteModuleMemory,
  GetAllMemoryPushConfigs,
  GetAllMemoryPushStatuses,
  GetEnabledAgents,
  GetMainMemory,
  GetRemoteHostDetail,
  ListModuleMemories,
  ListRemoteHosts,
  PushSelectedMemory,
  SaveMainMemory,
  SaveMemoryPushConfig,
  SaveModuleMemory,
  SetModuleMemoryEnabled,
} from '../lib/backend'

type MainMemoryItem = { content: string; updatedAt: string }
type ModuleItem = { name: string; content: string; enabled: boolean; updatedAt: string }
type PushStatus = MemoryPushStatus
type PushStatusMap = Record<string, PushStatus>
type PushConfigMap = Record<string, { mode: string; autoPush: boolean }>
type DrawerState =
  | { type: 'none' }
  | { type: 'main' }
  | { type: 'module'; name: string }
type NewModuleState = { open: boolean; name: string; content: string; nameError: string }

function statusColor(status: PushStatus): string {
  if (status === 'synced') return 'var(--color-success, #22c55e)'
  if (status === 'pendingPush') return 'var(--color-warning, #f97316)'
  return 'var(--text-muted)'
}

type MemoryListData = {
  mainMemory: MainMemoryItem | null
  modules: ModuleItem[]
  agents: domain.AgentProfile[]
  pushStatuses: PushStatusMap
  pushConfigs: PushConfigMap
}

const MEMORY_LIST_CACHE_KEY = 'memory.list'

export default function Memory() {
  const { t } = useLanguage()
  const cachedList = readListCache<MemoryListData>(MEMORY_LIST_CACHE_KEY)
  const [mainMemory, setMainMemory] = useState<MainMemoryItem | null>(cachedList?.mainMemory ?? null)
  const [modules, setModules] = useState<ModuleItem[]>(cachedList?.modules ?? [])
  const [agents, setAgents] = useState<domain.AgentProfile[]>(cachedList?.agents ?? [])
  const [pushStatuses, setPushStatuses] = useState<PushStatusMap>(cachedList?.pushStatuses ?? {})
  const [pushConfigs, setPushConfigs] = useState<PushConfigMap>(cachedList?.pushConfigs ?? {})
  const [drawerState, setDrawerState] = useState<DrawerState>({ type: 'none' })
  const [drawerContent, setDrawerContent] = useState('')
  const [drawerInitialContent, setDrawerInitialContent] = useState('')
  const [drawerTab, setDrawerTab] = useState<'edit' | 'preview'>('edit')
  const [batchPushMode, setBatchPushMode] = useState(false)
  const [batchPushState, setBatchPushState] = useState(createMemoryBatchPushState())
  const [agentPanelState, setAgentPanelState] = useState(createAgentSyncPanelState)
  const [searchQuery, setSearchQuery] = useState('')
  const [newModule, setNewModule] = useState<NewModuleState>({ open: false, name: '', content: '', nameError: '' })
  const [saving, setSaving] = useState(false)
  const [pushing, setPushing] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<ModuleItem | null>(null)
  const [deletingModule, setDeletingModule] = useState<string | null>(null)
  const [closeConfirmOpen, setCloseConfirmOpen] = useState(false)
  const [enterBatchPushAfterClose, setEnterBatchPushAfterClose] = useState(false)

  const availableAgents = agents ?? []
  const enabledAutoSyncCount = availableAgents.filter(
    agent => getMemoryAutoSyncMode(pushConfigs[agent.name]) !== 'off',
  ).length
  const drawerModuleName = drawerState.type === 'module' ? drawerState.name : ''
  const drawerModule = drawerState.type === 'module' ? modules.find(module => module.name === drawerModuleName) : undefined
  const drawerDirty = drawerState.type !== 'none' && drawerContent !== drawerInitialContent
  const previewHtml = drawerContent ? renderMemoryMarkdown(drawerContent) : ''
  const batchPushReady = isMemoryBatchPushReady(batchPushState)
  const selectedMemoryCount = 1 + batchPushState.selectedModules.length
  const memoryStatusEntries = buildMemoryPushStatusEntries(availableAgents, pushStatuses)
  const drawerMetrics = getMemoryDrawerMetrics(window.innerWidth)
  const deletePreview = deleteTarget
    ? buildModuleDeletePreview(
      drawerState.type === 'module' && drawerState.name === deleteTarget.name ? drawerContent : deleteTarget.content,
    )
    : ''
  const loadAllRef = useRef<() => Promise<void>>(async () => {})
  const noticeToastID = useRef<string | null>(null)

  useEffect(() => {
    setAgentPanelState(prev => syncAgentSyncPanelForBatchMode(prev, batchPushMode))
  }, [batchPushMode])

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

  const loadAll = async () => {
    try {
      const { data, stale } = await loadListData(MEMORY_LIST_CACHE_KEY, async () => {
        const [mm, mods, statuses, configs, enabledAgents, remoteHosts] = await Promise.all([
          GetMainMemory(),
          ListModuleMemories(),
          GetAllMemoryPushStatuses(),
          GetAllMemoryPushConfigs(),
          GetEnabledAgents(),
          ListRemoteHosts().catch(() => []),
        ])
        const remoteAgentEntries: Array<domain.AgentProfile & { displayLabel?: string }> = []
        for (const rh of (remoteHosts ?? []).filter(h => h.enabled && !h.hidden)) {
          try {
            const detail = await GetRemoteHostDetail(rh.id)
            for (const ag of (detail?.agents ?? []).filter(a => a.enabled && a.memoryPath)) {
              const tkey = buildRemoteTargetKey(rh.id, ag.name)
              remoteAgentEntries.push({
                name: tkey,
                pushDir: ag.pushDir,
                scanDirs: ag.scanDirs,
                memoryPath: ag.memoryPath,
                rulesDir: ag.rulesDir,
                agentsDir: ag.agentsDir,
                mcpConfigPath: ag.mcpConfigPath,
                hooksConfigPath: ag.hooksConfigPath ?? '',
                enabled: true,
                custom: ag.custom,
                displayLabel: `${rh.name} / ${getMemoryAgentLabel(ag.name)}`,
              })
            }
          } catch {
            // ignore unreachable metadata
          }
        }
        const statusMap: PushStatusMap = {}
        for (const status of (statuses ?? []) as main.PushStatusDTO[]) {
          statusMap[status.agentType] = status.status as PushStatus
        }
        const configMap: PushConfigMap = {}
        for (const config of (configs ?? []) as main.MemoryPushConfigDTO[]) {
          configMap[config.agentType] = { mode: config.mode, autoPush: config.autoPush }
        }
        return {
          mainMemory: mm as MainMemoryItem,
          modules: (mods ?? []) as ModuleItem[],
          agents: [...((enabledAgents ?? []) as domain.AgentProfile[]), ...remoteAgentEntries],
          pushStatuses: statusMap,
          pushConfigs: configMap,
        }
      })
      if (stale) return

      setMainMemory(data.mainMemory)
      setModules(data.modules)
      setAgents(data.agents)
      setPushStatuses(data.pushStatuses)
      setPushConfigs(data.pushConfigs)

      if (!drawerDirty && drawerState.type !== 'none') {
        const nextDrawerContent = drawerState.type === 'main'
          ? data.mainMemory?.content ?? ''
          : data.modules.find(module => module.name === drawerState.name)?.content ?? ''
        setDrawerContent(nextDrawerContent)
        setDrawerInitialContent(nextDrawerContent)
      }
    } catch (error) {
      console.error('Failed to load memory data', error)
    }
  }

  loadAllRef.current = loadAll

  useEffect(() => {
    void loadAll()
  }, [])

  useEffect(() => {
    return subscribeToEvents(register, createMemoryEventSubscriptions(() => {
      void loadAllRef.current()
    }))
  }, [])

  const filteredModules = modules.filter(module => {
    const query = searchQuery.trim().toLowerCase()
    if (!query) {
      return true
    }
    return module.name.toLowerCase().includes(query) || module.content.toLowerCase().includes(query)
  })

  const closeDrawerImmediate = () => {
    setDrawerState({ type: 'none' })
    setDrawerContent('')
    setDrawerInitialContent('')
    setDrawerTab('edit')
    setCloseConfirmOpen(false)
    setEnterBatchPushAfterClose(false)
  }

  const enterBatchPushSelection = () => {
    closeDrawerImmediate()
    setBatchPushMode(true)
    setBatchPushState(createMemoryBatchPushState())
    dismissNotice()
  }

  const requestCloseDrawer = (startBatchPushAfterClose = false) => {
    if (!drawerDirty) {
      closeDrawerImmediate()
      if (startBatchPushAfterClose) {
        enterBatchPushSelection()
      }
      return
    }
    setEnterBatchPushAfterClose(startBatchPushAfterClose)
    setCloseConfirmOpen(true)
  }

  const openDrawer = (state: DrawerState) => {
    if (batchPushMode) {
      return
    }

    let nextContent = ''
    if (state.type === 'main') {
      nextContent = mainMemory?.content ?? ''
    }
    if (state.type === 'module') {
      nextContent = modules.find(module => module.name === state.name)?.content ?? ''
    }

    setDrawerState(state)
    setDrawerContent(nextContent)
    setDrawerInitialContent(nextContent)
    setDrawerTab('edit')
    setCloseConfirmOpen(false)
    setEnterBatchPushAfterClose(false)
  }

  const handleSaveDrawer = async (closeAfterSave = false): Promise<boolean> => {
    setSaving(true)
    try {
      if (drawerState.type === 'main') {
        const result = await SaveMainMemory(drawerContent)
        setMainMemory(result as MainMemoryItem)
      } else if (drawerState.type === 'module') {
        const name = drawerState.name
        const result = await SaveModuleMemory(name, drawerContent)
        setModules(prev => prev.map(module => (module.name === name ? result as ModuleItem : module)))
      } else {
        return true
      }

      setDrawerInitialContent(drawerContent)
      await loadAll()
      if (closeAfterSave) {
        closeDrawerImmediate()
      }
      return true
    } catch (error) {
      console.error('Save failed', error)
      return false
    } finally {
      setSaving(false)
    }
  }

  const handleConfirmSaveAndClose = async () => {
    const shouldEnterBatchPush = enterBatchPushAfterClose
    setCloseConfirmOpen(false)
    setEnterBatchPushAfterClose(false)
    const saved = await handleSaveDrawer(true)
    if (saved && shouldEnterBatchPush) {
      enterBatchPushSelection()
    }
  }

  const handleDiscardAndClose = () => {
    const shouldEnterBatchPush = enterBatchPushAfterClose
    closeDrawerImmediate()
    if (shouldEnterBatchPush) {
      enterBatchPushSelection()
    }
  }

  const handleAutoSyncModeChange = async (agentType: string, nextMode: 'off' | 'merge' | 'takeover') => {
    const nextConfig = getMemoryPushConfigForAutoSyncMode(nextMode)
    try {
      await SaveMemoryPushConfig(agentType, nextConfig.mode, nextConfig.autoPush)
      setPushConfigs(prev => ({ ...prev, [agentType]: nextConfig }))
      await loadAll()
    } catch (error) {
      console.error('SaveMemoryPushConfig failed', error)
    }
  }

  const handleStartBatchPush = async () => {
    if (!batchPushReady) {
      return
    }

    setPushing(true)
    showNotice('progress', t('memory.pushingBatch'))
    try {
      const results = await PushSelectedMemory(batchPushState.selectedAgents, batchPushState.selectedModules, batchPushState.mode)
      const hasFailures = ((results ?? []) as main.PushResultDTO[]).some(result => !result.success)
      await loadAll()
      if (hasFailures) {
        showNotice('error', t('memory.pushPartialFailed'))
        return
      }
      showNotice('success', t('memory.pushSuccess'))
      setBatchPushMode(false)
      setBatchPushState(createMemoryBatchPushState())
    } catch (error) {
      showNotice('error', t('memory.pushFailed'))
      console.error('PushSelectedMemory failed', error)
    } finally {
      setPushing(false)
    }
  }

  const handleOpenInEditor = async () => {
    if (drawerState.type === 'none') return
    const memoryType = drawerState.type === 'main' ? 'main' : 'module'
    const memoryName = drawerState.type === 'module' ? drawerState.name : ''
    try {
      await shell.OpenMemoryInEditor(memoryType, memoryName)
    } catch (error) {
      console.error('OpenMemoryInEditor failed', error)
    }
  }

  const handleCreateModule = async () => {
    const name = newModule.name.trim()
    if (!/^[a-z0-9][a-z0-9-]*$/.test(name)) {
      setNewModule(prev => ({ ...prev, nameError: 'Invalid name. Use a-z, 0-9, -' }))
      return
    }
    try {
      await CreateModuleMemory(name, newModule.content)
      setNewModule({ open: false, name: '', content: '', nameError: '' })
      await loadAll()
    } catch (error: unknown) {
      setNewModule(prev => ({ ...prev, nameError: String((error as Error)?.message ?? error) }))
    }
  }

  const handleDeleteModule = async () => {
    if (!deleteTarget) return
    const name = deleteTarget.name
    setDeletingModule(name)
    try {
      await DeleteModuleMemory(name)
      if (drawerState.type === 'module' && drawerState.name === name) {
        closeDrawerImmediate()
      }
      setDeleteTarget(null)
      await loadAll()
    } catch (error) {
      console.error('DeleteModuleMemory failed', error)
      // Rethrow so the GlassDialogClose action keeps the pane open on failure.
      throw error
    } finally {
      setDeletingModule(null)
    }
  }

  const handleToggleModuleEnabled = async (module: ModuleItem) => {
    try {
      await SetModuleMemoryEnabled(module.name, !module.enabled)
      dismissNotice()
      await loadAll()
    } catch (error) {
      showNotice('error', String((error as Error)?.message ?? error))
      await loadAll()
      console.error('SetModuleMemoryEnabled failed', error)
    }
  }

  return (
    <div className="flex h-full flex-col" style={{ background: 'var(--bg-base)' }}>
      <div
        className="flex items-center gap-3 px-6 py-3"
        style={{ borderBottom: '1px solid var(--border-base)' }}
      >
        <GlassInput
          size="md"
          type="search"
          placeholder={t('memory.searchPlaceholder')}
          value={searchQuery}
          onValueChange={value => setSearchQuery(value)}
          clearLabel={t('common.clear')}
          start={<Search />}
          className="w-[280px]"
        />
        <div className="flex-1" />
        {!batchPushMode && (
          <>
            <GlassButton
              size="md"
              icon={<Plus />}
              iconPosition="start"
              onClick={() => setNewModule(prev => ({ ...prev, open: true }))}
            >
              {t('memory.newModule')}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              icon={<Upload />}
              iconPosition="start"
              onClick={() => {
                if (drawerState.type !== 'none') {
                  requestCloseDrawer(true)
                  return
                }
                enterBatchPushSelection()
              }}
            >
              {t('memory.batchPush')}
            </GlassButton>
          </>
        )}
        {batchPushMode && (
          <>
            <GlassButton
              size="md"
              onClick={() => {
                setBatchPushMode(false)
                setBatchPushState(createMemoryBatchPushState())
              }}
            >
              {t('common.cancel')}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              icon={pushing ? <RefreshCw className="animate-spin" /> : <Upload />}
              iconPosition="start"
              onClick={handleStartBatchPush}
              disabled={!batchPushReady || pushing}
            >
              {t('memory.startBatchPush')}
            </GlassButton>
          </>
        )}
      </div>

      <div className="px-6 pt-4">
        <AgentSyncPanel
          title={batchPushMode ? t('memory.batchPushTargets') : t('memory.autoSyncPanelTitle')}
          hint={batchPushMode ? t('memory.batchPushHint', { count: selectedMemoryCount }) : t('memory.autoSyncPanelHint')}
          summary={
            !batchPushMode && availableAgents.length > 0
              ? t('common.autoSyncSummary', { enabled: enabledAutoSyncCount, total: availableAgents.length })
              : undefined
          }
          expanded={agentPanelState.expanded}
          onToggle={() => setAgentPanelState(prev => toggleAgentSyncPanel(prev, batchPushMode))}
          headerActions={
            batchPushMode ? (
              <div className="flex items-center gap-2">
                <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('memory.pushMode')}:</span>
                <GlassTabs
                  aria-label={t('memory.pushMode')}
                  size="md"
                  value={batchPushState.mode}
                  onValueChange={value => setBatchPushState(prev => ({ ...prev, mode: value as 'merge' | 'takeover' }))}
                  highlightClassName="bg-[var(--bg-elevated)]"
                  options={[
                    { value: 'merge', label: t('memory.mergeModeLabel') },
                    { value: 'takeover', label: t('memory.takeoverModeLabel') },
                  ]}
                />
              </div>
            ) : undefined
          }
        >
          {!batchPushMode ? (
            availableAgents.length === 0 ? (
              <p className="text-sm" style={{ color: 'var(--text-muted)' }}>
                {t('memory.noAgentsConfigured')}
              </p>
            ) : (
              <div className="flex flex-col gap-2.5">
                {availableAgents.map(agent => {
                  const currentMode = getMemoryAutoSyncMode(pushConfigs[agent.name])
                  const status = pushStatuses[agent.name] ?? 'neverPushed'
                  const label = (agent as domain.AgentProfile & { displayLabel?: string }).displayLabel ?? getMemoryAgentLabel(agent.name)
                  const remote = isRemoteTargetKey(agent.name)
                  return (
                    <div
                      key={agent.name}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-xl px-3 py-2"
                      style={{ background: 'var(--bg-hover)' }}
                    >
                      <div className="flex items-center gap-2">
                        <span
                          className="inline-block rounded-full"
                          style={{ width: 8, height: 8, background: statusColor(status) }}
                        />
                        <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>
                          {label}
                        </span>
                        {remote && (
                          <span
                            className="text-[10px] px-1.5 py-0.5 rounded font-medium"
                            style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }}
                          >
                            SSH
                          </span>
                        )}
                      </div>
                      <GlassTabs
                        aria-label={label}
                        size="md"
                        value={currentMode}
                        onValueChange={value => void handleAutoSyncModeChange(agent.name, value as 'off' | 'merge' | 'takeover')}
                        highlightClassName="bg-[var(--bg-elevated)]"
                        options={[
                          { value: 'off', label: t('memory.autoSyncOff') },
                          { value: 'merge', label: t('memory.autoSyncMerge') },
                          { value: 'takeover', label: t('memory.autoSyncTakeover') },
                        ]}
                      />
                    </div>
                  )
                })}
              </div>
            )
          ) : (
            availableAgents.length === 0 ? (
              <p className="text-sm" style={{ color: 'var(--text-muted)' }}>
                {t('memory.noAgentsConfigured')}
              </p>
            ) : (
              <div className="flex flex-wrap gap-2">
                {availableAgents.map(agent => {
                  const selected = batchPushState.selectedAgents.includes(agent.name)
                  const label = (agent as domain.AgentProfile & { displayLabel?: string }).displayLabel ?? getMemoryAgentLabel(agent.name)
                  const remote = isRemoteTargetKey(agent.name)
                  return (
                    <button
                      key={agent.name}
                      onClick={() => setBatchPushState(prev => ({
                        ...prev,
                        selectedAgents: toggleMemoryBatchAgent(prev.selectedAgents, agent.name),
                      }))}
                      className="inline-flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-lg"
                      style={{
                        background: selected ? 'var(--active-surface)' : 'var(--bg-hover)',
                        color: selected ? 'var(--active-text)' : 'var(--text-muted)',
                        border: selected ? '1px solid var(--active-border)' : '1px solid var(--border-base)',
                      }}
                    >
                      <span>{label}</span>
                      {remote && (
                        <span
                          className="text-[9px] px-1 rounded"
                          style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }}
                        >
                          SSH
                        </span>
                      )}
                    </button>
                  )
                })}
              </div>
            )
          )}
        </AgentSyncPanel>
      </div>

      <div
        className="flex-1 overflow-auto p-6"
        onScroll={e => setAgentPanelState(prev => collapseAgentSyncPanelOnScroll(prev, batchPushMode, e.currentTarget.scrollTop))}
      >
        <div
          className="mb-6 rounded-xl p-4 relative"
          onClick={() => openDrawer({ type: 'main' })}
          style={{
            background: batchPushMode ? 'var(--active-surface)' : 'var(--bg-surface)',
            border: batchPushMode ? '1px solid var(--active-border)' : '1px solid var(--border-base)',
            borderLeft: '4px solid var(--accent-primary)',
            cursor: batchPushMode ? 'default' : 'pointer',
          }}
        >
          {batchPushMode && (
            <div className="absolute top-3 right-3 flex items-center gap-1.5">
              <CheckSquare size={16} style={{ color: 'var(--accent-primary)' }} />
              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                {t('memory.required')}
              </span>
            </div>
          )}
          <div className="flex items-start justify-between gap-4">
            <div className="flex-1 min-w-0">
              <div className="flex items-center gap-2 mb-1">
                <Brain size={16} style={{ color: 'var(--accent-primary)' }} />
                <span className="font-semibold text-sm" style={{ color: 'var(--text-primary)' }}>
                  {t('memory.mainMemory')}
                </span>
              </div>
              <p className="text-xs mb-2" style={{ color: 'var(--text-muted)' }}>
                {t('memory.mainMemoryDesc')}
              </p>
              {mainMemory?.content && (
                <pre
                  className="text-xs whitespace-pre-wrap break-all"
                  style={{
                    color: 'var(--text-secondary)',
                    fontFamily: 'inherit',
                    display: '-webkit-box',
                    WebkitLineClamp: 3,
                    WebkitBoxOrient: 'vertical',
                    overflow: 'hidden',
                  } as React.CSSProperties}
                >
                  {buildModuleDeletePreview(mainMemory.content, 3)}
                </pre>
              )}
            </div>
            <div className="flex flex-col gap-1 items-end shrink-0">
              {memoryStatusEntries.map(entry => {
                const status = entry.status
                return (
                  <div key={entry.agentType} className="flex items-center gap-1" title={entry.label}>
                    <span
                      className="inline-block rounded-full"
                      style={{ width: 6, height: 6, background: statusColor(status) }}
                    />
                    <span className="text-xs" style={{ color: 'var(--text-muted)' }}>
                      {entry.label}
                    </span>
                  </div>
                )
              })}
            </div>
          </div>
        </div>

        {filteredModules.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 gap-2">
            <Brain size={32} style={{ color: 'var(--text-muted)' }} />
            <p className="text-sm" style={{ color: 'var(--text-muted)' }}>
              {searchQuery ? t('memory.noSearchResults') : t('memory.noModules')}
            </p>
          </div>
        ) : (
          <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
            {filteredModules.map(module => {
              const selected = batchPushState.selectedModules.includes(module.name)
              return (
                <div
                  key={module.name}
                  className="rounded-xl p-4 relative"
                  onClick={() => {
                    if (batchPushMode) {
                      setBatchPushState(prev => ({
                        ...prev,
                        selectedModules: toggleMemoryBatchModule(prev.selectedModules, module.name),
                      }))
                      return
                    }
                    openDrawer({ type: 'module', name: module.name })
                  }}
                  style={{
                    background: selected ? 'var(--active-surface)' : 'var(--bg-surface)',
                    border: selected ? '1px solid var(--active-border)' : '1px solid var(--border-base)',
                    cursor: 'pointer',
                  }}
                  onMouseEnter={event => { event.currentTarget.style.boxShadow = '0 2px 8px rgba(0,0,0,0.1)' }}
                  onMouseLeave={event => { event.currentTarget.style.boxShadow = '' }}
                >
                  {batchPushMode && (
                    <label
                      className="absolute top-3 right-3"
                      onClick={event => event.stopPropagation()}
                    >
                      <Checkbox
                        size="sm"
                        label=""
                        checked={selected}
                        onChange={() => {
                          setBatchPushState(prev => ({
                            ...prev,
                            selectedModules: toggleMemoryBatchModule(prev.selectedModules, module.name),
                          }))
                        }}
                      />
                      <span className="sr-only">{module.name}</span>
                    </label>
                  )}
                  <div className="mb-1 flex items-center gap-2 pr-8">
                    <p className="font-medium text-sm truncate" style={{ color: 'var(--text-primary)' }}>
                      {module.name}
                    </p>
                    <span
                      className="inline-flex items-center rounded-full px-2 py-0.5 text-[10px]"
                      style={{
                        color: getMemoryModuleStatusColor(module.enabled),
                        border: `1px solid ${getMemoryModuleStatusColor(module.enabled)}`,
                      }}
                    >
                      {module.enabled ? t('memory.moduleEnabled') : t('memory.moduleDisabled')}
                    </span>
                  </div>
                  {module.content && (
                    <pre
                      className="text-xs whitespace-pre-wrap break-all mb-2"
                      style={{
                        color: 'var(--text-secondary)',
                        fontFamily: 'inherit',
                        display: '-webkit-box',
                        WebkitLineClamp: 2,
                        WebkitBoxOrient: 'vertical',
                        overflow: 'hidden',
                      } as React.CSSProperties}
                    >
                      {buildModuleDeletePreview(module.content, 2)}
                    </pre>
                  )}
                  <div className="mb-2 flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2 text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      <span
                        className="inline-block rounded-full"
                        style={{ width: 6, height: 6, background: getMemoryModuleStatusColor(module.enabled) }}
                      />
                      <span>
                        {module.enabled ? t('memory.moduleEnabledHint') : t('memory.moduleDisabledHint')}
                      </span>
                    </div>
                    {!batchPushMode && (
                      <button
                        onClick={event => {
                          event.stopPropagation()
                          void handleToggleModuleEnabled(module)
                        }}
                        className="text-[11px] px-2 py-1 rounded-lg"
                        style={{ color: 'var(--text-muted)', border: '1px solid var(--border-base)' }}
                      >
                        {module.enabled ? t('memory.disableModule') : t('memory.enableModule')}
                      </button>
                    )}
                  </div>
                  <div className="flex flex-col gap-1">
                    <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      {t('memory.moduleRefHint')}
                    </p>
                    {batchPushMode && !module.enabled && (
                      <p className="text-[11px]" style={{ color: 'var(--color-warning, #f97316)' }}>
                        {t('memory.batchPushDisabledModuleHint')}
                      </p>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      {drawerState.type !== 'none' && (
        <button
          type="button"
          aria-label={t('common.close')}
          onClick={() => requestCloseDrawer(false)}
          className="fixed inset-0"
          style={{
            background: 'rgba(15, 23, 42, 0.18)',
            border: 'none',
            zIndex: 30,
          }}
        />
      )}

      {drawerState.type !== 'none' && (
        <aside
          className="flex flex-col"
          style={{
            position: 'fixed',
            top: 0,
            right: 0,
            bottom: 0,
            width: drawerMetrics.width,
            maxWidth: drawerMetrics.maxWidth,
            minWidth: drawerMetrics.minWidth,
            borderLeft: '1px solid var(--border-base)',
            background: 'var(--bg-surface)',
            boxShadow: '-16px 0 36px rgba(15, 23, 42, 0.14)',
            zIndex: 40,
          }}
        >
          <div
            className="flex flex-wrap items-center justify-between gap-2 px-4 py-3"
            style={{ borderBottom: '1px solid var(--border-base)' }}
          >
            <div className="flex items-center gap-2 min-w-0">
              <span className="font-semibold text-sm truncate" style={{ color: 'var(--text-primary)' }}>
                {drawerState.type === 'main' ? t('memory.mainMemory') : drawerModuleName}
              </span>
              {drawerModule && (() => {
                const status = getMemoryModuleStatus(drawerModule.enabled)
                return (
                  <span
                    className="inline-flex items-center rounded-full px-2 py-0.5 text-[10px]"
                    style={{
                      color: getMemoryModuleStatusColor(status === 'enabled'),
                      border: `1px solid ${getMemoryModuleStatusColor(status === 'enabled')}`,
                    }}
                  >
                    {status === 'enabled' ? t('memory.moduleEnabled') : t('memory.moduleDisabled')}
                  </span>
                )
              })()}
            </div>
            <div className="flex items-center gap-2">
              {drawerState.type === 'module' ? (
                <GlassButtonGroup
                  aria-label={drawerModuleName}
                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                >
                  <GlassButtonGroupItem
                    reveal={t('memory.openInEditor')}
                    onClick={() => { void handleOpenInEditor() }}
                  >
                    <ExternalLink />
                  </GlassButtonGroupItem>
                  {drawerModule && (
                    <>
                      <GlassButtonGroupItem onClick={() => { void handleToggleModuleEnabled(drawerModule) }}>
                        {drawerModule.enabled ? t('memory.disableModule') : t('memory.enableModule')}
                      </GlassButtonGroupItem>
                      <GlassButtonGroupItem
                        onClick={() => { setDeleteTarget(drawerModule) }}
                        disabled={deletingModule === drawerModuleName}
                        className="text-[var(--color-error)]"
                      >
                        {t('memory.deleteModule')}
                      </GlassButtonGroupItem>
                    </>
                  )}
                </GlassButtonGroup>
              ) : (
                <GlassButton
                  size="md"
                  material="tinted"
                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                  icon={<ExternalLink />}
                  iconPosition="start"
                  onClick={() => { void handleOpenInEditor() }}
                >
                  {t('memory.openInEditor')}
                </GlassButton>
              )}
              <GlassButton
                size="md"
                material="tinted"
                className="w-10 !px-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                aria-label={t('common.close')}
                onClick={() => requestCloseDrawer(false)}
              >
                <X />
              </GlassButton>
            </div>
          </div>

          <div className="px-4 py-2" style={{ borderBottom: '1px solid var(--border-base)' }}>
            <GlassTabs
              aria-label={`${t('memory.editTab')} / ${t('memory.previewTab')}`}
              size="md"
              value={drawerTab}
              onValueChange={value => setDrawerTab(value as 'edit' | 'preview')}
              highlightClassName="bg-[var(--bg-elevated)]"
              options={[
                { value: 'edit', label: t('memory.editTab') },
                { value: 'preview', label: t('memory.previewTab') },
              ]}
            />
          </div>

          <div className="flex-1 overflow-auto">
            {drawerTab === 'edit' ? (
              <textarea
                value={drawerContent}
                onChange={event => setDrawerContent(event.target.value)}
                placeholder={t('memory.contentPlaceholder')}
                className="w-full h-full resize-none outline-none p-4 text-sm"
                style={{
                  background: 'transparent',
                  color: 'var(--text-primary)',
                  fontFamily: 'monospace',
                  minHeight: 200,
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
                  <span className="text-sm" style={{ color: 'var(--text-muted)' }}>
                    {t('memory.contentPlaceholder')}
                  </span>
                )}
              </div>
            )}
          </div>

          <div
            className="p-4"
            style={{ borderTop: '1px solid var(--border-base)' }}
          >
            <GlassButton
              size="md"
              material="tinted"
              className="w-full bg-[var(--btn-primary-bg)] text-white"
              icon={saving ? <RefreshCw className="animate-spin" /> : undefined}
              iconPosition="start"
              onClick={() => handleSaveDrawer(false)}
              disabled={saving}
            >
              {saving ? t('common.saving') : t('common.save')}
            </GlassButton>
          </div>
        </aside>
      )}

      <GlassDialog
        open={closeConfirmOpen}
        onOpenChange={open => {
          if (!open) {
            setCloseConfirmOpen(false)
            setEnterBatchPushAfterClose(false)
          }
        }}
      >
        <GlassDialogContent className="w-[min(27.5rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('memory.unsavedChangesTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('memory.unsavedChangesHint')}</GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose
              onClick={() => {
                setCloseConfirmOpen(false)
                setEnterBatchPushAfterClose(false)
              }}
            >
              {t('memory.keepEditing')}
            </GlassDialogClose>
            <GlassDialogClose variant="destructive" onClick={handleDiscardAndClose}>
              {t('memory.discardChanges')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => { void handleConfirmSaveAndClose() }}>
              {t('memory.saveAndClose')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      <GlassDialog
        open={deleteTarget !== null}
        dismissible={deletingModule === null}
        onOpenChange={(open, details) => {
          if (open) return
          if (deletingModule !== null) {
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
          <GlassDialogTitle>{t('memory.deleteConfirmTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('memory.deleteConfirmDesc')}</GlassDialogDescription>
          {deleteTarget && (
            <div
              className="min-h-0 max-h-48 overflow-y-auto rounded-xl px-3 py-3 text-sm"
              style={{
                background: 'var(--bg-base)',
                color: 'var(--text-primary)',
                border: '1px solid var(--border-base)',
              }}
            >
              <div className="font-medium mb-1">{deleteTarget.name}</div>
              {deletePreview && (
                <div className="whitespace-pre-line" style={{ color: 'var(--text-secondary)' }}>
                  {deletePreview}
                </div>
              )}
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose
              onClick={() => setDeleteTarget(null)}
              disabled={deletingModule !== null}
            >
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              action={handleDeleteModule}
              disabled={deletingModule !== null}
            >
              {deletingModule !== null ? t('common.delete') : t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      <GlassDialog
        open={newModule.open}
        onOpenChange={(next, details) => {
          if (next) return
          // The pane is fully controlled by the parent: Create keeps it open until
          // the module is created (failure shows the name error below the field).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setNewModule(prev => ({ ...prev, open: false }))
        }}
      >
        <GlassDialogContent className="w-[min(26.25rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('memory.newModuleTitle')}</GlassDialogTitle>
          <Field name="module-name">
            <FieldLabel className="mb-2 block text-xs font-medium opacity-60">Name</FieldLabel>
            <GlassInput
              size="lg"
              value={newModule.name}
              onValueChange={value => setNewModule(prev => ({ ...prev, name: value, nameError: '' }))}
              placeholder={t('memory.moduleNamePlaceholder')}
              clearLabel={t('common.clear')}
              className="w-full"
            />
          </Field>
          {newModule.nameError && (
            <p className="text-xs" style={{ color: 'var(--color-error, #ef4444)' }}>{newModule.nameError}</p>
          )}
          <div>
            <label className="text-xs block mb-1" style={{ color: 'var(--text-muted)' }}>Content</label>
            <textarea
              value={newModule.content}
              onChange={event => setNewModule(prev => ({ ...prev, content: event.target.value }))}
              placeholder={t('memory.contentPlaceholder')}
              rows={5}
              className="w-full px-3 py-2 rounded-lg text-sm outline-none resize-none"
              style={{
                background: 'var(--bg-hover)',
                border: '1px solid var(--border-base)',
                color: 'var(--text-primary)',
                fontFamily: 'monospace',
              }}
            />
          </div>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setNewModule({ open: false, name: '', content: '', nameError: '' })}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => { void handleCreateModule() }}>
              {t('memory.createModule')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

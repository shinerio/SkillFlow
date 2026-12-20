import { useCallback, useEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react'
import { register, shell } from '../lib/shell'
import ConflictDialog from '../components/ConflictDialog'
import MarkdownPreview from '../components/MarkdownPreview'
import SkillListControls from '../components/SkillListControls'
import SkillStatusStrip from '../components/SkillStatusStrip'
import SkillTooltip from '../components/SkillTooltip'
import SyncSkillCard from '../components/SyncSkillCard'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
import { toast } from '@/components/liquid-glass/glass-toast'
import { ToolIcon } from '../config/toolIcons'
import { useLanguage } from '../contexts/LanguageContext'
import { useSkillStatusVisibility } from '../contexts/SkillStatusVisibilityContext'
import { buildAgentMemoryEntries } from '../lib/agentMemoryPreview'
import {
  ConnectRemoteHost,
  DeleteAgentSkill,
  GetAgentMCPPreview,
  GetAgentMemoryPreview,
  GetAgentSubagentsPreview,
  GetEnabledAgents,
  GetRemoteHostDetail,
  GetSkillMetaByPath,
  ImportAgentSubagent,
  ImportMCPFromAgents,
  ListAgentSkills,
  ListCategories,
  ListRemoteHosts,
  PullFromAgent,
  PullFromAgentForce,
  ReadAgentSkillFile,
  RefreshRemoteHostState,
  RemoveAgentMCPServer,
  RemoveAgentSubagent,
  ScanAgentSkills,
  SyncOutdatedSkillsToHost,
} from '../lib/backend'
import RemoteHostDialog from '../components/RemoteHostDialog'
import { VaultDialog, type VaultDialogMode } from '../components/VaultDialog'
import { resolveVaultPromptMode } from '../lib/vaultErrors'
import {
  buildRemoteTargetKey,
  isRemoteTargetKey,
  parseTargetKey,
  type RemoteHostDetail,
  type RemoteHostSummary,
} from '../lib/remoteHosts'
import { copyTextToClipboard } from '../lib/clipboard'
import { createToolSkillsEventSubscriptions } from '../lib/dashboardSkillSettings'
import { filterAndSortSkills, type SkillSortOrder } from '../lib/skillList'
import {
  createToolSkillsPullState,
  getToolSkillsVisibleNotImportedPaths,
  isToolSkillsPullReady,
  syncToolSkillsPullVisibleSelection,
  toggleToolSkillsPullAllVisible,
  toggleToolSkillsPullPath,
  toggleToolSkillsPullVisibleNotImported,
} from '../lib/toolSkillsPullState'
import {
  buildToolSkillsNavItems,
  getSettledValue,
  getToolSkillsSearchPlaceholder,
  resolveCurrentAgentProfile,
  resolveSelectedAgentTarget,
  splitAgentSkillEntries,
} from '../lib/toolSkillsManagement'
import {
  filterAndSortMcpEntries,
  filterAndSortSubagentEntries,
  getDefaultToolSkillsPanel,
  type ToolSkillsPanel,
} from '../lib/toolSkillsPanels'
import { subscribeToEvents } from '../lib/wailsEvents'
import { readListCache, writeListCache, loadListData } from '../lib/listDataCache'
import {
  AlertCircle,
  ArrowDownToLine,
  ArrowUpToLine,
  Bot,
  Brain,
  Check,
  CheckSquare,
  Copy,
  Download,
  FolderOpenDot,
  Lock,
  Plug,
  Plus,
  RefreshCw,
  ScanLine,
  Server,
  Settings,
  Trash2,
} from 'lucide-react'

type AgentMemoryRuleItem = {
  name: string
  path: string
  content: string
  managed: boolean
}

type AgentMemoryPreviewItem = {
  agentName: string
  memoryPath: string
  rulesDir: string
  mainExists: boolean
  mainContent: string
  rulesDirExists: boolean
  rules: AgentMemoryRuleItem[]
}

type AgentSkillEntry = {
  name: string
  path: string
  source?: string
  imported?: boolean
  pushed?: boolean
  pushedAgents?: string[]
  seenInAgentScan?: boolean
}

type AgentMCPServerItem = {
  name: string
  transport: string
  command?: string
  args?: string[]
  url?: string
  enabled: boolean
  envKeys?: { key: string; likelySecret: boolean; hasValue: boolean }[]
  headerKeys?: { key: string; likelySecret: boolean; hasValue: boolean }[]
  managed: boolean
  inLibrary: boolean
}

type AgentMCPPreviewItem = {
  agentName: string
  mcpConfigPath: string
  fileExists: boolean
  servers: AgentMCPServerItem[]
  parseError?: string
}

type AgentSubagentItem = {
  name: string
  displayName?: string
  description?: string
  emoji?: string
  vibe?: string
  filePath: string
  content: string
  inLibrary: boolean
  importable: boolean
}

type AgentSubagentsPreviewItem = {
  agentName: string
  agentsDir: string
  dirExists: boolean
  subagents: AgentSubagentItem[]
}

const defaultCategory = 'Default'

type ToolsBaseData = {
  agents: any[]
  categories: string[]
}

const TOOLS_BASE_CACHE_KEY = 'tools.base'
const toolAgentSkillsCacheKey = (agentName: string) => `tools.agent.${agentName}`

function mergeToolsBaseCache(patch: Partial<ToolsBaseData>) {
  const current = readListCache<ToolsBaseData>(TOOLS_BASE_CACHE_KEY) ?? { agents: [], categories: [] }
  writeListCache(TOOLS_BASE_CACHE_KEY, { ...current, ...patch })
}

export default function ToolSkills() {
  const { t } = useLanguage()
  const visibility = useSkillStatusVisibility('myAgents')
  const cachedBase = readListCache<ToolsBaseData>(TOOLS_BASE_CACHE_KEY)
  const initialCachedTarget = resolveSelectedAgentTarget('', cachedBase?.agents ?? [])
  const [agents, setAgents] = useState<any[]>(cachedBase?.agents ?? [])
  const [categories, setCategories] = useState<string[]>(cachedBase?.categories ?? [])
  const [selectedTarget, setSelectedTarget] = useState<string>(initialCachedTarget)
  const [agentSkills, setAgentSkills] = useState<AgentSkillEntry[]>(
    (initialCachedTarget ? readListCache<AgentSkillEntry[]>(toolAgentSkillsCacheKey(initialCachedTarget)) : undefined) ?? [],
  )
  const [memoryPreview, setMemoryPreview] = useState<AgentMemoryPreviewItem | null>(null)
  const [memoryLoading, setMemoryLoading] = useState(false)
  const [memoryError, setMemoryError] = useState('')
  const [mcpPreview, setMcpPreview] = useState<AgentMCPPreviewItem | null>(null)
  const [mcpLoading, setMcpLoading] = useState(false)
  const [mcpError, setMcpError] = useState('')
  const [mcpRemoveTarget, setMcpRemoveTarget] = useState<string | null>(null)
  const [mcpActionBusy, setMcpActionBusy] = useState<string | null>(null)
  const [subagentsPreview, setSubagentsPreview] = useState<AgentSubagentsPreviewItem | null>(null)
  const [subagentsLoading, setSubagentsLoading] = useState(false)
  const [subagentsError, setSubagentsError] = useState('')
  const [subagentDetailTarget, setSubagentDetailTarget] = useState<AgentSubagentItem | null>(null)
  const [subagentRemoveTarget, setSubagentRemoveTarget] = useState<AgentSubagentItem | null>(null)
  const [subagentActionBusy, setSubagentActionBusy] = useState<string | null>(null)
  const [loading, setLoading] = useState(!cachedBase)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [activePanel, setActivePanel] = useState<ToolSkillsPanel>(getDefaultToolSkillsPanel())
  const [selectMode, setSelectMode] = useState(false)
  const [selectedPaths, setSelectedPaths] = useState<Set<string>>(new Set())
  const [deleting, setDeleting] = useState(false)
  const [pullMode, setPullMode] = useState(false)
  const [scanned, setScanned] = useState<any[]>([])
  const [scanning, setScanning] = useState(false)
  const [pulling, setPulling] = useState(false)
  const [pullState, setPullState] = useState(createToolSkillsPullState(defaultCategory))
  const [scanError, setScanError] = useState('')
  const [pullConflicts, setPullConflicts] = useState<string[]>([])
  const [pullDone, setPullDone] = useState(false)

  // Remote hosts state
  const [remoteHosts, setRemoteHosts] = useState<RemoteHostSummary[]>([])
  const [remoteHostDetails, setRemoteHostDetails] = useState<Record<string, RemoteHostDetail>>({})
  const [hostDialogOpen, setHostDialogOpen] = useState(false)
  const [editingHostId, setEditingHostId] = useState<string | null>(null)
  const [connectingHostId, setConnectingHostId] = useState<string | null>(null)
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('init')
  const [pendingConnectHostId, setPendingConnectHostId] = useState<string | null>(null)
  const [syncingHostId, setSyncingHostId] = useState<string | null>(null)

  const loadRemoteHosts = useCallback(async () => {
    try {
      const list = ((await ListRemoteHosts()) ?? []).filter(h => !h.hidden)
      setRemoteHosts(list)
      const detailsEntries = await Promise.all(
        list.filter(h => h.enabled).map(async h => {
          try {
            const d = await GetRemoteHostDetail(h.id)
            return [h.id, d] as const
          } catch {
            return null
          }
        }),
      )
      const nextMap: Record<string, RemoteHostDetail> = {}
      for (const entry of detailsEntries) {
        if (entry) nextMap[entry[0]] = entry[1]
      }
      setRemoteHostDetails(nextMap)
    } catch {
      // keep existing state on transient errors
    }
  }, [])

  const selectedRef = useMemo(() => parseTargetKey(selectedTarget), [selectedTarget])
  const selectedIsRemote = !selectedRef.isLocal
  const selectedRemoteHost = useMemo(
    () => (selectedIsRemote ? remoteHosts.find(h => h.id === selectedRef.hostId) ?? null : null),
    [remoteHosts, selectedIsRemote, selectedRef.hostId],
  )
  const selectedRemoteAgent = useMemo(() => {
    if (!selectedIsRemote) return null
    const detail = remoteHostDetails[selectedRef.hostId]
    return detail?.agents?.find(a => a.name === selectedRef.agentName) ?? null
  }, [remoteHostDetails, selectedIsRemote, selectedRef.agentName, selectedRef.hostId])

  const openOrCopyPath = useCallback((targetPath: string) => {
    if (!targetPath) return
    if (selectedIsRemote) {
      void copyTextToClipboard(targetPath).then(() => toast.success(t('remoteHosts.pathCopied')))
      return
    }
    void shell.OpenPath(targetPath)
  }, [selectedIsRemote, t])

  const resetSkillModes = useCallback(() => {
    setSelectMode(false)
    setSelectedPaths(new Set())
    setPullMode(false)
    setScanned([])
    setScanning(false)
    setPulling(false)
    setPullState(createToolSkillsPullState(categories[0] ?? defaultCategory))
    setScanError('')
    setPullConflicts([])
    setPullDone(false)
  }, [categories])

  const loadCategories = useCallback(async () => {
    const listedCategories = await ListCategories()
    const nextCategories = (listedCategories ?? []).filter(Boolean)
    setCategories(nextCategories)
    mergeToolsBaseCache({ categories: nextCategories })
  }, [])

  const loadAgentView = useCallback(async (agentName: string) => {
    const cachedSkills = readListCache<AgentSkillEntry[]>(toolAgentSkillsCacheKey(agentName))
    if (cachedSkills) setAgentSkills(cachedSkills)
    setLoading(!cachedSkills)
    try {
      const [enabledAgentsResult, detailedEntriesResult] = await Promise.allSettled([
        GetEnabledAgents(),
        loadListData(toolAgentSkillsCacheKey(agentName), () => ListAgentSkills(agentName)),
      ])
      const enabledAgents = getSettledValue(enabledAgentsResult, []) ?? []
      setAgents(enabledAgents)
      mergeToolsBaseCache({ agents: enabledAgents })
      if (detailedEntriesResult.status === 'fulfilled') {
        if (!detailedEntriesResult.value.stale) {
          setAgentSkills((detailedEntriesResult.value.data ?? []) as AgentSkillEntry[])
        }
      } else if (!cachedSkills) {
        setAgentSkills([])
      }
      return enabledAgents
    } finally {
      setLoading(false)
    }
  }, [])

  const loadMemoryPreview = useCallback(async (agentName: string) => {
    setMemoryLoading(true)
    setMemoryError('')
    try {
      const preview = await GetAgentMemoryPreview(agentName)
      setMemoryPreview((preview ?? null) as AgentMemoryPreviewItem | null)
    } catch (error) {
      console.error('Failed to load agent memory preview', error)
      setMemoryPreview(null)
      setMemoryError(t('toolSkills.memoryLoadFailed'))
    } finally {
      setMemoryLoading(false)
    }
  }, [t])

  const loadMcpPreview = useCallback(async (agentName: string) => {
    setMcpLoading(true)
    setMcpError('')
    try {
      const preview = await GetAgentMCPPreview(agentName)
      setMcpPreview((preview ?? null) as AgentMCPPreviewItem | null)
    } catch (error) {
      console.error('Failed to load agent MCP preview', error)
      setMcpPreview(null)
      setMcpError(t('toolSkills.mcpLoadFailed'))
    } finally {
      setMcpLoading(false)
    }
  }, [t])

  const loadSubagentsPreview = useCallback(async (agentName: string) => {
    setSubagentsLoading(true)
    setSubagentsError('')
    try {
      const preview = await GetAgentSubagentsPreview(agentName)
      setSubagentsPreview((preview ?? null) as AgentSubagentsPreviewItem | null)
    } catch (error) {
      console.error('Failed to load agent subagents preview', error)
      setSubagentsPreview(null)
      setSubagentsError(t('toolSkills.subagentsLoadFailed'))
    } finally {
      setSubagentsLoading(false)
    }
  }, [t])

  const handleConnectHost = useCallback(async (hostId: string) => {
    setConnectingHostId(hostId)
    try {
      const updated = await ConnectRemoteHost(hostId)
      await loadRemoteHosts()
      toast.success(t('remoteHosts.connected', { name: updated.name }))
      if (selectedIsRemote && selectedRef.hostId === hostId) {
        void loadAgentView(selectedTarget)
        if (activePanel === 'memory') void loadMemoryPreview(selectedTarget)
        if (activePanel === 'mcp') void loadMcpPreview(selectedTarget)
        if (activePanel === 'subagents') void loadSubagentsPreview(selectedTarget)
      }
    } catch (e: any) {
      const promptMode = resolveVaultPromptMode(e)
      if (promptMode) {
        setPendingConnectHostId(hostId)
        setVaultDialogMode(promptMode)
        setVaultDialogOpen(true)
      } else {
        toast.error(String(e?.message ?? e ?? ''))
      }
      await loadRemoteHosts()
    } finally {
      setConnectingHostId(null)
    }
  }, [activePanel, loadAgentView, loadMcpPreview, loadMemoryPreview, loadRemoteHosts, loadSubagentsPreview, selectedIsRemote, selectedRef.hostId, selectedTarget, t])

  const handleSyncOutdatedHost = useCallback(async (hostId: string) => {
    setSyncingHostId(hostId)
    try {
      const results = (await SyncOutdatedSkillsToHost(hostId)) ?? []
      const ok = results.filter(r => r.ok).length
      const fail = results.length - ok
      toast.success(t('remoteHosts.syncCompleted', { ok: String(ok), fail: String(fail) }))
      await RefreshRemoteHostState(hostId).catch(() => {})
      await loadRemoteHosts()
      if (selectedIsRemote && selectedRef.hostId === hostId) {
        await loadAgentView(selectedTarget)
      }
    } catch (e: any) {
      toast.error(String(e?.message ?? e ?? ''))
    } finally {
      setSyncingHostId(null)
    }
  }, [loadAgentView, loadRemoteHosts, selectedIsRemote, selectedRef.hostId, selectedTarget, t])

  const reloadSelected = useCallback(async () => {
    await loadCategories()
    await loadRemoteHosts()
    const enabledAgents = (await GetEnabledAgents()) ?? []
    setAgents(enabledAgents)
    const nextTarget = isRemoteTargetKey(selectedTarget)
      ? selectedTarget
      : resolveSelectedAgentTarget(selectedTarget, enabledAgents)
    if (nextTarget !== selectedTarget) {
      setSelectedTarget(nextTarget)
    }
    if (!nextTarget) {
      setAgentSkills([])
      setMemoryPreview(null)
      setMcpPreview(null)
      setSubagentsPreview(null)
      setLoading(false)
      return
    }
    await loadAgentView(nextTarget)
    if (activePanel === 'memory') {
      await loadMemoryPreview(nextTarget)
    } else if (activePanel === 'mcp') {
      await loadMcpPreview(nextTarget)
    } else if (activePanel === 'subagents') {
      await loadSubagentsPreview(nextTarget)
    }
  }, [
    activePanel,
    loadAgentView,
    loadCategories,
    loadMcpPreview,
    loadMemoryPreview,
    loadSubagentsPreview,
    selectedTarget,
  ])

  useEffect(() => {
    void (async () => {
      const hasCachedBase = Boolean(readListCache<ToolsBaseData>(TOOLS_BASE_CACHE_KEY))
      if (!hasCachedBase) setLoading(true)
      try {
        const [enabledAgentsResult, categoriesResult] = await Promise.allSettled([
          GetEnabledAgents(),
          ListCategories(),
        ])
        const enabledAgents = getSettledValue(enabledAgentsResult, []) ?? []
        const listedCategories = (getSettledValue(categoriesResult, []) ?? []).filter(Boolean)
        setAgents(enabledAgents)
        setCategories(listedCategories)
        if (enabledAgentsResult.status === 'fulfilled' && categoriesResult.status === 'fulfilled') {
          writeListCache(TOOLS_BASE_CACHE_KEY, { agents: enabledAgents, categories: listedCategories })
        }
        const initialTarget = resolveSelectedAgentTarget('', enabledAgents)
        setSelectedTarget(initialTarget)
        if (initialTarget) {
          const cachedSkills = readListCache<AgentSkillEntry[]>(toolAgentSkillsCacheKey(initialTarget))
          if (cachedSkills) setAgentSkills(cachedSkills)
          try {
            const { data, stale } = await loadListData(toolAgentSkillsCacheKey(initialTarget), () => ListAgentSkills(initialTarget))
            if (!stale) setAgentSkills((data ?? []) as AgentSkillEntry[])
          } catch {
            if (!cachedSkills) setAgentSkills([])
          }
        } else {
          setAgentSkills([])
        }
      } finally {
        setLoading(false)
      }
    })()
  }, [])

  useEffect(() => {
    void loadRemoteHosts()
  }, [loadRemoteHosts])

  useEffect(() => {
    return subscribeToEvents(register, [
      ['remote.host.status_changed', () => { void loadRemoteHosts() }],
    ])
  }, [loadRemoteHosts])

  useEffect(() => {
    if (!selectedTarget) return
    return subscribeToEvents(register, createToolSkillsEventSubscriptions(() => { void reloadSelected() }))
  }, [reloadSelected, selectedTarget])

  const agentNavItems = useMemo(() => buildToolSkillsNavItems(agents), [agents])
  const availableCategories = useMemo(
    () => categories.length > 0 ? categories : [defaultCategory],
    [categories],
  )
  const { pushSkills, scanOnlySkills } = useMemo(
    () => splitAgentSkillEntries(agentSkills),
    [agentSkills],
  )
  const filteredPushSkills = useMemo(
    () => filterAndSortSkills(pushSkills, search, sortOrder, skill => skill.name ?? ''),
    [pushSkills, search, sortOrder],
  )
  const filteredScanOnlySkills = useMemo(
    () => filterAndSortSkills(scanOnlySkills, search, sortOrder, skill => skill.name ?? ''),
    [scanOnlySkills, search, sortOrder],
  )
  const filteredScanned = useMemo(
    () => filterAndSortSkills(scanned, search, sortOrder, skill => skill.name ?? ''),
    [scanned, search, sortOrder],
  )
  const visibleNotImportedPaths = useMemo(
    () => getToolSkillsVisibleNotImportedPaths(filteredScanned),
    [filteredScanned],
  )
  const memoryEntries = useMemo(
    () => buildAgentMemoryEntries(memoryPreview),
    [memoryPreview],
  )
  const filteredMemoryEntries = useMemo(() => {
    const query = search.trim().toLocaleLowerCase()
    if (!query) return memoryEntries
    return memoryEntries.filter(entry =>
      entry.title.toLocaleLowerCase().includes(query) ||
      entry.path.toLocaleLowerCase().includes(query) ||
      entry.content.toLocaleLowerCase().includes(query),
    )
  }, [memoryEntries, search])

  const mainMemoryEntry = useMemo(
    () => filteredMemoryEntries.find(entry => entry.kind === 'main') ?? null,
    [filteredMemoryEntries],
  )
  const ruleEntries = useMemo(
    () => filteredMemoryEntries.filter(entry => entry.kind === 'rule'),
    [filteredMemoryEntries],
  )

  const filteredMcpEntries = useMemo(
    () => filterAndSortMcpEntries(mcpPreview?.servers ?? [], search, sortOrder),
    [mcpPreview, search, sortOrder],
  )

  const filteredSubagentEntries = useMemo(
    () => filterAndSortSubagentEntries(subagentsPreview?.subagents ?? [], search, sortOrder),
    [subagentsPreview, search, sortOrder],
  )

  const resultCount = !selectedTarget
    ? 0
    : activePanel === 'memory'
      ? filteredMemoryEntries.length
      : activePanel === 'mcp'
        ? filteredMcpEntries.length
        : activePanel === 'subagents'
          ? filteredSubagentEntries.length
          : pullMode
            ? filteredScanned.length
            : filteredPushSkills.length + filteredScanOnlySkills.length

  const searchPlaceholder = selectedTarget && pullMode
    ? t('toolSkills.searchPullPlaceholder')
    : getToolSkillsSearchPlaceholder(activePanel, t)

  const currentAgent = useMemo(
    () => resolveCurrentAgentProfile(selectedTarget, agents, selectedRemoteAgent, selectedIsRemote),
    [agents, selectedIsRemote, selectedRemoteAgent, selectedTarget],
  )

  const allSelected = filteredPushSkills.length > 0 && filteredPushSkills.every(skill => selectedPaths.has(skill.path))
  const allPullSelected = filteredScanned.length > 0 && filteredScanned.every(skill => pullState.selectedPaths.includes(skill.path))
  const allNotImportedSelected = visibleNotImportedPaths.length > 0 && visibleNotImportedPaths.every(path => pullState.selectedPaths.includes(path))
  const pullReady = isToolSkillsPullReady(pullState)
  const showingMemoryPanel = Boolean(selectedTarget) && activePanel === 'memory'
  const showingMcpPanel = Boolean(selectedTarget) && activePanel === 'mcp'
  const showingSubagentsPanel = Boolean(selectedTarget) && activePanel === 'subagents'
  const showingPullMode = Boolean(selectedTarget) && activePanel === 'skills' && pullMode
  const showingBrowseView = Boolean(selectedTarget) && activePanel === 'skills' && !pullMode
  // A toolbar row holding a GlassSelect is a 48px row: every control in it takes lg.
  const toolbarControlSize = showingPullMode ? 'lg' : 'md'

  const selectTarget = async (target: string) => {
    setSelectedTarget(target)
    setSearch('')
    setMemoryPreview(null)
    setMemoryError('')
    setMcpPreview(null)
    setMcpError('')
    setSubagentsPreview(null)
    setSubagentsError('')
    setSubagentDetailTarget(null)
    setSubagentRemoveTarget(null)
    resetSkillModes()
    await loadAgentView(target)
    if (activePanel === 'memory') {
      await loadMemoryPreview(target)
    } else if (activePanel === 'mcp') {
      await loadMcpPreview(target)
    } else if (activePanel === 'subagents') {
      await loadSubagentsPreview(target)
    }
  }

  const selectPanel = async (panel: ToolSkillsPanel) => {
    setActivePanel(panel)
    if (panel !== 'skills') {
      resetSkillModes()
    }
    if (!selectedTarget) return
    if (panel === 'memory') {
      await loadMemoryPreview(selectedTarget)
    } else if (panel === 'mcp') {
      await loadMcpPreview(selectedTarget)
    } else if (panel === 'subagents') {
      await loadSubagentsPreview(selectedTarget)
    }
  }

  const handleImportAgentMcpServer = async (serverName: string) => {
    if (!selectedTarget) return
    setMcpActionBusy(serverName)
    try {
      await ImportMCPFromAgents({
        overwrite: false,
        items: [{
          agentName: selectedTarget,
          serverName,
          targetName: serverName,
          adoptAsManaged: true,
        }],
      })
      await loadMcpPreview(selectedTarget)
    } catch (err: any) {
      setMcpError(String(err?.message ?? err))
    } finally {
      setMcpActionBusy(null)
    }
  }

  const confirmRemoveAgentMcpServer = async () => {
    if (!mcpRemoveTarget || !selectedTarget) return
    setMcpActionBusy(mcpRemoveTarget)
    try {
      await RemoveAgentMCPServer(selectedTarget, mcpRemoveTarget)
      setMcpRemoveTarget(null)
      await loadMcpPreview(selectedTarget)
    } catch (err: any) {
      setMcpError(String(err?.message ?? err))
    } finally {
      setMcpActionBusy(null)
    }
  }

  const handleImportAgentSubagent = async (entry: AgentSubagentItem) => {
    if (!selectedTarget) return
    setSubagentActionBusy(entry.filePath)
    setSubagentsError('')
    try {
      const importedName = await ImportAgentSubagent(selectedTarget, entry.filePath)
      toast.success(t('toolSkills.subagentImported', { name: importedName || entry.displayName || entry.name }))
      await loadSubagentsPreview(selectedTarget)
    } catch (err: any) {
      setSubagentsError(String(err?.message ?? err))
    } finally {
      setSubagentActionBusy(null)
    }
  }

  const confirmRemoveAgentSubagent = async () => {
    if (!subagentRemoveTarget || !selectedTarget) return
    setSubagentActionBusy(subagentRemoveTarget.filePath)
    setSubagentsError('')
    try {
      await RemoveAgentSubagent(selectedTarget, subagentRemoveTarget.filePath)
      setSubagentRemoveTarget(null)
      await loadSubagentsPreview(selectedTarget)
    } catch (err: any) {
      setSubagentsError(String(err?.message ?? err))
    } finally {
      setSubagentActionBusy(null)
    }
  }

  const handleDelete = async (skillPath: string) => {
    if (!selectedTarget) return
    await DeleteAgentSkill(selectedTarget, skillPath)
    await loadAgentView(selectedTarget)
  }

  const handleBatchDelete = async () => {
    if (!selectedTarget || selectedPaths.size === 0) return
    setDeleting(true)
    try {
      for (const path of selectedPaths) {
        await DeleteAgentSkill(selectedTarget, path)
      }
      setSelectedPaths(new Set())
      setSelectMode(false)
      await loadAgentView(selectedTarget)
    } finally {
      setDeleting(false)
    }
  }

  const toggleSelectPath = (path: string) => {
    setSelectedPaths(prev => {
      const next = new Set(prev)
      if (next.has(path)) {
        next.delete(path)
      } else {
        next.add(path)
      }
      return next
    })
  }

  const toggleSelectAll = () => {
    const visiblePaths = filteredPushSkills.map(skill => skill.path)
    setSelectedPaths(prev => {
      const next = new Set(prev)
      if (visiblePaths.every(path => next.has(path))) {
        visiblePaths.forEach(path => next.delete(path))
      } else {
        visiblePaths.forEach(path => next.add(path))
      }
      return next
    })
  }

  useEffect(() => {
    if (!selectMode) return
    const visiblePaths = new Set(filteredPushSkills.map(skill => skill.path))
    setSelectedPaths(prev => {
      const next = new Set([...prev].filter(path => visiblePaths.has(path)))
      return next.size === prev.size ? prev : next
    })
  }, [filteredPushSkills, selectMode])

  useEffect(() => {
    if (!pullMode) return
    const nextPaths = syncToolSkillsPullVisibleSelection(
      pullState.selectedPaths,
      filteredScanned.map(skill => skill.path),
    )
    const same = nextPaths.length === pullState.selectedPaths.length
      && nextPaths.every((path, index) => path === pullState.selectedPaths[index])
    if (same) return
    setPullState(prev => ({ ...prev, selectedPaths: nextPaths }))
  }, [filteredScanned, pullMode, pullState.selectedPaths])

  const pullDoneNotified = useRef(false)
  useEffect(() => {
    if (pullDone && !pullDoneNotified.current) {
      pullDoneNotified.current = true
      toast.success(t('toolSkills.pullDone'))
    } else if (!pullDone) {
      pullDoneNotified.current = false
    }
  }, [pullDone, t])

  const scanForPull = useCallback(async (agentName: string) => {
    setScanning(true)
    setScanned([])
    setScanError('')
    setPullConflicts([])
    setPullDone(false)
    try {
      const scannedSkills = await ScanAgentSkills(agentName)
      setScanned(scannedSkills ?? [])
      setPullState(prev => ({ ...prev, selectedPaths: [] }))
    } catch (error: any) {
      setScanError(String(error?.message ?? error ?? t('toolSkills.pullFailed')))
    } finally {
      setScanning(false)
    }
  }, [t])

  const enterPullMode = useCallback(async () => {
    if (!selectedTarget) return
    setSelectMode(false)
    setSelectedPaths(new Set())
    setPullMode(true)
    setPullState(createToolSkillsPullState(availableCategories[0] ?? defaultCategory))
    await scanForPull(selectedTarget)
  }, [availableCategories, scanForPull, selectedTarget])

  const exitPullMode = useCallback(() => {
    setPullMode(false)
    setPullState(createToolSkillsPullState(availableCategories[0] ?? defaultCategory))
    setScanned([])
    setScanError('')
    setPullConflicts([])
  }, [availableCategories])

  const handleStartPull = async () => {
    if (!selectedTarget || !pullReady) return
    setPulling(true)
    setScanError('')
    setPullDone(false)
    try {
      const conflicts = await PullFromAgent(selectedTarget, pullState.selectedPaths, pullState.targetCategory)
      if (conflicts && conflicts.length > 0) {
        setPullConflicts(conflicts)
        return
      }
      setPullDone(true)
      exitPullMode()
      await loadAgentView(selectedTarget)
    } catch (error: any) {
      setScanError(String(error?.message ?? error ?? t('toolSkills.pullFailed')))
    } finally {
      setPulling(false)
    }
  }

  const getNavStyle = (isActive: boolean) => isActive ? {
    background: 'var(--accent-glow)',
    color: 'var(--accent-primary)',
    border: '1px solid var(--border-accent)',
    boxShadow: 'var(--glow-accent-sm)',
  } : {
    color: 'var(--text-muted)',
    border: '1px solid transparent',
  }

  return (
    <div className="flex h-full overflow-hidden">
      <div className="w-56 shrink-0 p-3 flex flex-col gap-0.5 overflow-y-auto" style={{ borderRight: '1px solid var(--border-base)' }}>
        <div className="px-3 py-1.5 text-xs font-medium tracking-wide uppercase flex items-center justify-between" style={{ color: 'var(--text-muted)' }}>
          <span>{remoteHosts.length > 0 ? t('remoteHosts.localHost') : t('toolSkills.toolList')}</span>
        </div>
        {agentNavItems.map(item => (
          <button
            key={item.key}
            onClick={() => void selectTarget(item.key)}
            className="flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-left transition-all duration-150"
            style={getNavStyle(selectedTarget === item.key)}
          >
            <ToolIcon name={item.label} size={20} />
            <span className="truncate">{item.label}</span>
          </button>
        ))}
        {!loading && agentNavItems.length === 0 && (
          <p className="px-3 text-xs mt-2" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noTools')}</p>
        )}

        {/* Remote hosts sections */}
        {remoteHosts.map(rh => {
          const detail = remoteHostDetails[rh.id]
          const hostAgents = (detail?.agents ?? []).filter(a => a.enabled)
          const isConnected = rh.state === 'connected'
          const dotColor = isConnected
            ? 'var(--color-success)'
            : rh.state === 'vault_locked' || rh.state === 'host_key_untrusted'
              ? 'var(--color-warning)'
              : rh.state === 'unreachable' || rh.state === 'auth_failed'
                ? 'var(--color-error)'
                : 'var(--text-disabled)'
          return (
            <div key={rh.id} className="mt-3 pt-2 flex flex-col gap-0.5" style={{ borderTop: '1px solid var(--border-base)' }}>
              <div className="px-2 py-1 flex items-center gap-1.5">
                <span className="w-2 h-2 rounded-full shrink-0" style={{ background: dotColor }} />
                <span className="text-xs font-semibold truncate flex-1" style={{ color: 'var(--text-secondary)' }} title={rh.endpointLabel}>
                  {rh.name}
                </span>
                {!isConnected && (
                  <button
                    type="button"
                    onClick={() => void handleConnectHost(rh.id)}
                    disabled={connectingHostId === rh.id}
                    className="text-[10px] px-1.5 py-0.5 rounded cursor-pointer"
                    style={{ background: 'var(--bg-hover)', color: 'var(--accent-primary)' }}
                    title={t('remoteHosts.connect')}
                  >
                    {connectingHostId === rh.id ? '...' : t('remoteHosts.connect')}
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => { setEditingHostId(rh.id); setHostDialogOpen(true) }}
                  className="p-1 rounded hover:bg-[var(--bg-hover)] cursor-pointer"
                  style={{ color: 'var(--text-muted)' }}
                  title={t('remoteHosts.editHost')}
                >
                  <Settings size={12} />
                </button>
              </div>
              {rh.outdatedSkillCount > 0 && (
                <button
                  type="button"
                  disabled={syncingHostId === rh.id}
                  onClick={() => void handleSyncOutdatedHost(rh.id)}
                  className="mx-2 mb-1 px-2 py-1 rounded-lg text-[11px] text-left cursor-pointer"
                  style={{ background: 'rgba(245, 166, 35, 0.14)', color: 'var(--color-warning)' }}
                >
                  {syncingHostId === rh.id ? t('common.loading') : t('remoteHosts.syncOutdated', { count: String(rh.outdatedSkillCount) })}
                </button>
              )}
              {hostAgents.map(ag => {
                const tkey = buildRemoteTargetKey(rh.id, ag.name)
                return (
                  <button
                    key={tkey}
                    onClick={() => void selectTarget(tkey)}
                    className="flex items-center gap-2 px-3 py-1.5 rounded-lg text-sm text-left transition-all duration-150"
                    style={getNavStyle(selectedTarget === tkey)}
                  >
                    <ToolIcon name={ag.kind || ag.name} size={18} />
                    <span className="truncate">{ag.name}</span>
                  </button>
                )
              })}
            </div>
          )
        })}

        <div className="mt-auto pt-3" style={{ borderTop: '1px solid var(--border-base)' }}>
          <button
            type="button"
            onClick={() => { setEditingHostId(null); setHostDialogOpen(true) }}
            className="w-full flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--bg-hover)]"
            style={{ color: 'var(--accent-primary)', border: '1px dashed var(--border-base)' }}
          >
            <Plus size={14} />
            <span>{t('remoteHosts.addHost')}</span>
          </button>
        </div>
      </div>

      <div className="flex-1 flex flex-col overflow-hidden">
        {selectedTarget && (
          <div className="px-6 py-4 flex flex-col gap-4" style={{ borderBottom: '1px solid var(--border-base)' }}>
            <div className="flex items-center gap-3 flex-wrap">
              <div className="flex items-center gap-2">
                <ToolIcon name={selectedIsRemote ? (selectedRemoteAgent?.kind || selectedRef.agentName) : selectedTarget} size={22} />
                <span className="font-medium text-sm" style={{ color: 'var(--text-primary)' }}>
                  {selectedIsRemote
                    ? `${selectedRemoteHost?.name ?? selectedRef.hostId} / ${selectedRef.agentName}`
                    : selectedTarget}
                </span>
                {selectedIsRemote && selectedRemoteHost && (
                  <span
                    className="text-[11px] px-2 py-0.5 rounded-full flex items-center gap-1"
                    style={{
                      background: selectedRemoteHost.state === 'connected' ? 'rgba(66, 184, 131, 0.14)' : 'var(--bg-hover)',
                      color: selectedRemoteHost.state === 'connected' ? 'var(--color-success)' : 'var(--text-muted)',
                    }}
                  >
                    <Server size={11} />
                    <span>
                      {selectedRemoteHost.state === 'connected'
                        ? `${selectedRemoteHost.remoteOs}${selectedRemoteHost.latencyMs ? ` · ${selectedRemoteHost.latencyMs}ms` : ''}`
                        : t('remoteHosts.stateDisconnected')}
                    </span>
                  </span>
                )}
              </div>

              <GlassTabs
                aria-label={t('toolSkills.panelTabs')}
                size={toolbarControlSize}
                value={activePanel}
                onValueChange={value => { void selectPanel(value as ToolSkillsPanel) }}
                highlightClassName="bg-[var(--bg-elevated)]"
                options={[
                  { value: 'skills', label: t('toolSkills.panelSkills') },
                  { value: 'memory', label: t('toolSkills.panelMemory') },
                  { value: 'mcp', label: t('toolSkills.panelMcp') },
                  { value: 'subagents', label: t('toolSkills.panelSubagents') },
                ]}
              />

              <div className="flex-1" />

              {activePanel === 'skills' ? (
                selectMode ? (
                  <>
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
                      disabled={selectedPaths.size === 0 || deleting}
                    >
                      {t('common.delete')} {selectedPaths.size > 0 ? `(${selectedPaths.size})` : ''}
                    </GlassButton>
                    <GlassButton
                      size="md"
                      onClick={() => {
                        setSelectMode(false)
                        setSelectedPaths(new Set())
                      }}
                    >
                      {t('common.cancel')}
                    </GlassButton>
                  </>
                ) : pullMode ? (
                  <>
                    <GlassSelect
                      label={<span className="text-xs font-medium opacity-60">{t('toolSkills.pullTargetCategory')}</span>}
                      className="w-48"
                      value={pullState.targetCategory}
                      onValueChange={value => setPullState(prev => ({ ...prev, targetCategory: value ?? prev.targetCategory }))}
                      options={availableCategories.map(category => ({ value: category, label: category }))}
                    />
                    <GlassButton
                      size="lg"
                      icon={<CheckSquare />}
                      iconPosition="start"
                      onClick={() => setPullState(prev => ({
                        ...prev,
                        selectedPaths: toggleToolSkillsPullAllVisible(prev.selectedPaths, filteredScanned.map(skill => skill.path)),
                      }))}
                    >
                      {allPullSelected ? t('common.deselectAll') : t('common.selectAll')}
                    </GlassButton>
                    <GlassButton
                      size="lg"
                      icon={<CheckSquare />}
                      iconPosition="start"
                      onClick={() => setPullState(prev => ({
                        ...prev,
                        selectedPaths: toggleToolSkillsPullVisibleNotImported(prev.selectedPaths, visibleNotImportedPaths),
                      }))}
                      disabled={visibleNotImportedPaths.length === 0}
                    >
                      {allNotImportedSelected ? t('common.deselectAll') : t('toolSkills.selectNotImported')}
                    </GlassButton>
                    <GlassButton
                      size="lg"
                      material="tinted"
                      className="bg-[var(--btn-primary-bg)] text-white"
                      icon={pulling ? <RefreshCw className="animate-spin" /> : <ArrowDownToLine />}
                      iconPosition="start"
                      onClick={handleStartPull}
                      disabled={!pullReady || pulling}
                    >
                      {t('toolSkills.manualPullStart', { count: pullState.selectedPaths.length })}
                    </GlassButton>
                    <GlassButton size="lg" onClick={exitPullMode}>
                      {t('common.cancel')}
                    </GlassButton>
                  </>
                ) : (
                  <>
                    <GlassButton size="md" icon={<ArrowDownToLine />} iconPosition="start" onClick={() => void enterPullMode()}>
                      {t('toolSkills.manualPull')}
                    </GlassButton>
                    {filteredPushSkills.length > 0 && (
                      <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={() => setSelectMode(true)}>
                        {t('toolSkills.batchDelete')}
                      </GlassButton>
                    )}
                  </>
                )
              ) : null}
            </div>

            <SkillListControls
              search={search}
              onSearchChange={setSearch}
              sortOrder={sortOrder}
              onSortOrderChange={setSortOrder}
              placeholder={searchPlaceholder}
              resultLabel={t('toolSkills.showingNResults', { count: resultCount })}
            />
          </div>
        )}

        <div className="flex-1 min-h-0 p-6 overflow-y-auto space-y-6">
          {loading ? (
            <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>
          ) : !selectedTarget ? (
            <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
              {t('toolSkills.noTools')}
            </div>
          ) : showingMemoryPanel ? (
            <section className="space-y-6">
              <div className="flex items-center gap-2">
                <Brain size={14} style={{ color: 'var(--accent-primary)' }} className="shrink-0" />
                <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.memoryTitle')}</span>
                <div className="flex-1" />
                <GlassButton
                  size="md"
                  icon={<RefreshCw className={memoryLoading ? 'animate-spin' : ''} />}
                  iconPosition="start"
                  onClick={() => loadMemoryPreview(selectedTarget)}
                  disabled={memoryLoading}
                >
                  {t('toolSkills.memoryRefresh')}
                </GlassButton>
              </div>

              {memoryError ? (
                <p className="text-sm" style={{ color: 'var(--color-error)' }}>{memoryError}</p>
              ) : memoryLoading && !memoryPreview ? (
                <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
              ) : memoryPreview ? (
                <>
                  {mainMemoryEntry && (
                    <div className="card-base p-4">
                      <div className="flex items-start gap-3">
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2 mb-1">
                            <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.memoryFile')}</span>
                          </div>
                          {memoryPreview.memoryPath
                            ? <p className="text-xs break-all" style={{ color: 'var(--text-muted)' }}>{memoryPreview.memoryPath}</p>
                            : <p className="text-xs" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.memoryNotConfigured')}</p>
                          }
                        </div>
                        <GlassButton
                          size="md"
                          material="tinted"
                          className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                          icon={<FolderOpenDot />}
                          iconPosition="start"
                          onClick={() => { if (memoryPreview.memoryPath) openOrCopyPath(memoryPreview.memoryPath) }}
                          disabled={!memoryPreview.memoryPath}
                        >
                          {t('toolSkills.openFile')}
                        </GlassButton>
                      </div>
                      <div className="mt-4 rounded-lg border p-3 max-h-80 overflow-y-auto" style={{ borderColor: 'var(--border-base)', background: 'var(--bg-surface)' }}>
                        {!memoryPreview.memoryPath ? (
                          <p className="text-sm" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.memoryNotConfigured')}</p>
                        ) : !memoryPreview.mainExists ? (
                          <p className="text-sm" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.memoryFileMissing')}</p>
                        ) : (
                          <MarkdownPreview
                            content={mainMemoryEntry.content}
                            compact
                            empty={<p className="text-sm m-0" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.emptyContent')}</p>}
                          />
                        )}
                      </div>
                    </div>
                  )}

                  <div>
                    <div className="flex items-center gap-2 mb-4">
                      <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.rulesDir')}</span>
                      {memoryPreview.rulesDir
                        ? <span className="text-xs truncate" style={{ color: 'var(--text-muted)' }} title={memoryPreview.rulesDir}>{memoryPreview.rulesDir}</span>
                        : <span className="text-xs" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noPushDir')}</span>
                      }
                      <div className="flex-1" />
                      <GlassButton
                        size="md"
                        icon={<FolderOpenDot />}
                        iconPosition="start"
                        onClick={() => { if (memoryPreview.rulesDir) openOrCopyPath(memoryPreview.rulesDir) }}
                        disabled={!memoryPreview.rulesDir}
                      >
                        {t('toolSkills.openDir')}
                      </GlassButton>
                    </div>

                    {!memoryPreview.rulesDir ? (
                      <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.rulesNotConfigured')}</p>
                    ) : !memoryPreview.rulesDirExists ? (
                      <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.rulesDirMissing')}</p>
                    ) : ruleEntries.length === 0 ? (
                      <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>
                        {search.trim() ? t('toolSkills.noMemoryMatch') : t('toolSkills.noRuleFiles')}
                      </p>
                    ) : (
                      <div className="grid grid-cols-2 xl:grid-cols-3 gap-4">
                        {ruleEntries.map(entry => (
                          <div key={entry.key} className="card-base p-4">
                            <div className="flex items-start gap-3">
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center gap-2 mb-1">
                                  <span className="text-sm font-medium truncate" style={{ color: 'var(--text-primary)' }}>{entry.title}</span>
                                  {entry.managed && (
                                    <span className="px-2 py-0.5 rounded-full text-[11px] font-medium" style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)', border: '1px solid var(--border-accent)' }}>
                                      {t('toolSkills.managedRule')}
                                    </span>
                                  )}
                                </div>
                                <p className="text-xs break-all" style={{ color: 'var(--text-muted)' }}>{entry.path}</p>
                              </div>
                              <GlassButton
                                size="md"
                                material="tinted"
                                className="w-10 !px-0 shrink-0 bg-[var(--bg-overlay)] text-[var(--text-muted)]"
                                aria-label={t('toolSkills.openFile')}
                                title={t('toolSkills.openFile')}
                                onClick={() => openOrCopyPath(entry.path)}
                              >
                                <FolderOpenDot />
                              </GlassButton>
                            </div>
                            <div className="mt-3 rounded-lg border p-3 max-h-56 overflow-y-auto" style={{ borderColor: 'var(--border-base)', background: 'var(--bg-surface)' }}>
                              <MarkdownPreview
                                content={entry.content}
                                compact
                                empty={<p className="text-sm m-0" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.emptyContent')}</p>}
                              />
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </>
              ) : null}
            </section>
          ) : showingMcpPanel ? (
            <section className="space-y-6">
              <div className="flex items-center gap-2">
                <Plug size={14} style={{ color: 'var(--accent-primary)' }} className="shrink-0" />
                <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.mcpTitle')}</span>
                <div className="flex-1" />
                <GlassButton
                  size="md"
                  icon={<RefreshCw className={mcpLoading ? 'animate-spin' : ''} />}
                  iconPosition="start"
                  onClick={() => loadMcpPreview(selectedTarget)}
                  disabled={mcpLoading}
                >
                  {t('toolSkills.mcpRefresh')}
                </GlassButton>
              </div>

              {mcpError && (
                <p className="text-sm" style={{ color: 'var(--color-error)' }}>{mcpError}</p>
              )}

              {mcpLoading && !mcpPreview ? (
                <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
              ) : mcpPreview ? (
                <>
                  <div className="card-base p-4 flex items-center justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <span className="text-sm font-medium block mb-1" style={{ color: 'var(--text-primary)' }}>
                        {t('toolSkills.mcpConfigFile')}
                      </span>
                      {mcpPreview.mcpConfigPath ? (
                        <p className="text-xs font-mono break-all" style={{ color: 'var(--text-muted)' }}>
                          {mcpPreview.mcpConfigPath}
                        </p>
                      ) : (
                        <p className="text-xs" style={{ color: 'var(--text-disabled)' }}>
                          {t('toolSkills.mcpNotConfigured')}
                        </p>
                      )}
                    </div>
                    <GlassButton
                      size="md"
                      material="tinted"
                      className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                      icon={<FolderOpenDot />}
                      iconPosition="start"
                      onClick={() => { if (mcpPreview.mcpConfigPath) openOrCopyPath(mcpPreview.mcpConfigPath) }}
                      disabled={!mcpPreview.mcpConfigPath}
                    >
                      {t('toolSkills.openFile')}
                    </GlassButton>
                  </div>

                  {mcpPreview.parseError ? (
                    <div className="rounded-xl p-4 text-xs break-all" style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}>
                      {mcpPreview.parseError}
                    </div>
                  ) : !mcpPreview.mcpConfigPath ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.mcpNotConfigured')}</p>
                  ) : !mcpPreview.fileExists ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.mcpFileMissing')}</p>
                  ) : filteredMcpEntries.length === 0 ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>
                      {search.trim() ? t('toolSkills.mcpNoMatch') : t('toolSkills.mcpNoServers')}
                    </p>
                  ) : (
                    <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
                      {filteredMcpEntries.map(srv => {
                        const endpoint = srv.transport === 'stdio'
                          ? [srv.command, ...(srv.args ?? [])].filter(Boolean).join(' ')
                          : srv.url ?? ''
                        const keys = srv.transport === 'stdio' ? (srv.envKeys ?? []) : (srv.headerKeys ?? [])
                        return (
                          <div key={srv.name} className="card-base p-4 flex flex-col gap-3">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex flex-wrap items-center gap-1.5">
                                <span
                                  className="px-2 py-0.5 rounded text-[10px] font-mono uppercase font-semibold"
                                  style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)', border: '1px solid var(--border-base)' }}
                                >
                                  {srv.transport}
                                </span>
                                {srv.managed ? (
                                  <span
                                    className="px-2 py-0.5 rounded-full text-[11px] font-medium"
                                    style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)', border: '1px solid var(--border-accent)' }}
                                  >
                                    {t('toolSkills.managedMcp')}
                                  </span>
                                ) : (
                                  <span
                                    className="px-2 py-0.5 rounded-full text-[11px]"
                                    style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)', border: '1px solid var(--border-base)' }}
                                  >
                                    {t('toolSkills.unmanagedMcp')}
                                  </span>
                                )}
                                {srv.inLibrary && (
                                  <span
                                    className="px-2 py-0.5 rounded-full text-[11px]"
                                    style={{ background: 'rgba(52,211,153,0.12)', color: 'var(--color-success)' }}
                                  >
                                    {t('toolSkills.inLibraryMcp')}
                                  </span>
                                )}
                              </div>
                            </div>

                            <p className="text-sm font-semibold truncate" style={{ color: 'var(--text-primary)' }}>
                              {srv.name}
                            </p>

                            <div
                              className="rounded-lg px-2.5 py-1.5 font-mono text-xs truncate"
                              style={{ background: 'var(--bg-panel)', border: '1px solid var(--border-base)', color: 'var(--text-secondary)' }}
                              title={endpoint}
                            >
                              {endpoint}
                            </div>

                            {keys.length > 0 && (
                              <div className="flex flex-wrap gap-1">
                                {keys.map(k => (
                                  <span
                                    key={k.key}
                                    className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono"
                                    style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)', border: '1px solid var(--border-base)' }}
                                  >
                                    {k.likelySecret && <Lock size={10} />}
                                    {k.key}
                                  </span>
                                ))}
                              </div>
                            )}

                            <div className="mt-auto pt-2 flex items-center justify-between gap-2" style={{ borderTop: '1px solid var(--border-base)' }}>
                              {!srv.inLibrary ? (
                                <GlassButton
                                  size="md"
                                  material="tinted"
                                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                                  icon={<Download />}
                                  iconPosition="start"
                                  disabled={mcpActionBusy === srv.name}
                                  onClick={() => handleImportAgentMcpServer(srv.name)}
                                >
                                  {t('toolSkills.importToMyMcp')}
                                </GlassButton>
                              ) : (
                                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                                  ✓ {t('toolSkills.inLibraryMcp')}
                                </span>
                              )}
                              <GlassButton
                                size="md"
                                material="tinted"
                                className="bg-[var(--color-error)] text-white"
                                icon={<Trash2 />}
                                iconPosition="start"
                                onClick={() => setMcpRemoveTarget(srv.name)}
                              >
                                {t('toolSkills.removeMcp')}
                              </GlassButton>
                            </div>
                          </div>
                        )
                      })}
                    </div>
                  )}
                </>
              ) : null}
            </section>
          ) : showingSubagentsPanel ? (
            <section className="space-y-6">
              <div className="flex items-center gap-2">
                <Bot size={14} style={{ color: 'var(--accent-primary)' }} className="shrink-0" />
                <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.subagentsTitle')}</span>
                <div className="flex-1" />
                <GlassButton
                  size="md"
                  icon={<RefreshCw className={subagentsLoading ? 'animate-spin' : ''} />}
                  iconPosition="start"
                  onClick={() => loadSubagentsPreview(selectedTarget)}
                  disabled={subagentsLoading}
                >
                  {t('toolSkills.subagentsRefresh')}
                </GlassButton>
              </div>

              {subagentsError && (
                <p className="text-sm" style={{ color: 'var(--color-error)' }}>{subagentsError}</p>
              )}

              {subagentsLoading && !subagentsPreview ? (
                <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
              ) : subagentsPreview ? (
                <>
                  <div className="card-base p-4 flex items-center justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <span className="text-sm font-medium block mb-1" style={{ color: 'var(--text-primary)' }}>
                        {t('toolSkills.subagentsDir')}
                      </span>
                      {subagentsPreview.agentsDir ? (
                        <p className="text-xs font-mono break-all" style={{ color: 'var(--text-muted)' }}>
                          {subagentsPreview.agentsDir}
                        </p>
                      ) : (
                        <p className="text-xs" style={{ color: 'var(--text-disabled)' }}>
                          {t('toolSkills.subagentsNotConfigured')}
                        </p>
                      )}
                    </div>
                    <GlassButton
                      size="md"
                      material="tinted"
                      className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                      icon={<FolderOpenDot />}
                      iconPosition="start"
                      onClick={() => { if (subagentsPreview.agentsDir) openOrCopyPath(subagentsPreview.agentsDir) }}
                      disabled={!subagentsPreview.agentsDir}
                    >
                      {t('toolSkills.openDir')}
                    </GlassButton>
                  </div>

                  {!subagentsPreview.agentsDir ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.subagentsNotConfigured')}</p>
                  ) : !subagentsPreview.dirExists ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.subagentsDirMissing')}</p>
                  ) : filteredSubagentEntries.length === 0 ? (
                    <p className="text-sm pl-2" style={{ color: 'var(--text-disabled)' }}>
                      {search.trim() ? t('toolSkills.subagentsNoMatch') : t('toolSkills.subagentsNoItems')}
                    </p>
                  ) : (
                    <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
                      {filteredSubagentEntries.map(entry => (
                        <div
                          key={entry.filePath}
                          onClick={() => setSubagentDetailTarget(entry)}
                          className="card-base p-4 flex flex-col gap-3 cursor-pointer group"
                        >
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-1.5">
                              {entry.inLibrary ? (
                                <span
                                  className="px-2 py-0.5 rounded-full text-[11px]"
                                  style={{ background: 'rgba(52,211,153,0.12)', color: 'var(--color-success)' }}
                                >
                                  {t('toolSkills.inLibrarySubagent')}
                                </span>
                              ) : (
                                <span
                                  className="px-2 py-0.5 rounded-full text-[11px]"
                                  style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)', border: '1px solid var(--border-base)' }}
                                >
                                  {t('toolSkills.localSubagent')}
                                </span>
                              )}
                            </div>
                            <button
                              type="button"
                              onClick={(event) => {
                                event.stopPropagation()
                                openOrCopyPath(entry.filePath)
                              }}
                              title={t('toolSkills.openFile')}
                              className="p-1 rounded opacity-0 group-hover:opacity-100 transition-opacity"
                              style={{ color: 'var(--text-muted)' }}
                            >
                              <FolderOpenDot size={13} />
                            </button>
                          </div>

                          <div className="min-w-0">
                            <p className="text-sm font-semibold truncate" style={{ color: 'var(--text-primary)' }}>
                              {entry.emoji ? `${entry.emoji} ` : ''}{entry.displayName || entry.name}
                            </p>
                            {entry.description && (
                              <p className="mt-1 line-clamp-2 text-xs" style={{ color: 'var(--text-secondary)' }}>
                                {entry.description}
                              </p>
                            )}
                          </div>

                          <div
                            className="rounded-lg px-2.5 py-1.5 font-mono text-[11px] truncate"
                            style={{ background: 'var(--bg-panel)', border: '1px solid var(--border-base)', color: 'var(--text-muted)' }}
                            title={entry.filePath}
                          >
                            {entry.filePath}
                          </div>

                          <div
                            className="mt-auto pt-2 flex items-center justify-between gap-2"
                            style={{ borderTop: '1px solid var(--border-base)' }}
                            onClick={(event) => event.stopPropagation()}
                          >
                            {!entry.inLibrary && entry.importable ? (
                              <GlassButton
                                size="md"
                                material="tinted"
                                className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                                icon={<Download />}
                                iconPosition="start"
                                disabled={subagentActionBusy === entry.filePath}
                                onClick={() => void handleImportAgentSubagent(entry)}
                              >
                                {t('toolSkills.importToMySubagents')}
                              </GlassButton>
                            ) : entry.inLibrary ? (
                              <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                                ✓ {t('toolSkills.inLibrarySubagent')}
                              </span>
                            ) : (
                              <span />
                            )}
                            <GlassButton
                              size="md"
                              material="tinted"
                              className="bg-[var(--color-error)] text-white"
                              icon={<Trash2 />}
                              iconPosition="start"
                              disabled={subagentActionBusy === entry.filePath}
                              onClick={() => setSubagentRemoveTarget(entry)}
                            >
                              {t('toolSkills.removeSubagent')}
                            </GlassButton>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              ) : null}
            </section>
          ) : showingPullMode ? (
            <section className="space-y-4">
              <div className="flex items-center gap-2">
                <ArrowDownToLine size={14} style={{ color: 'var(--accent-primary)' }} className="shrink-0" />
                <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.manualPullTitle')}</span>
              </div>

              {scanning ? (
                <p className="text-sm pl-5" style={{ color: 'var(--text-muted)' }}>{t('toolSkills.scanning')}</p>
              ) : scanError ? (
                <div className="flex items-start gap-2 rounded-lg px-4 py-3 text-sm" style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}>
                  <AlertCircle size={16} className="mt-0.5 shrink-0" />
                  <span className="flex-1">{scanError}</span>
                </div>
              ) : scanned.length === 0 ? (
                <div className="flex items-center gap-2 rounded-lg px-4 py-3 text-sm" style={{ background: 'rgba(251,191,36,0.1)', border: '1px solid rgba(251,191,36,0.3)', color: 'var(--color-warning)' }}>
                  <AlertCircle size={16} className="shrink-0" />
                  <span>{t('toolSkills.emptyWarning')}</span>
                </div>
              ) : filteredScanned.length === 0 ? (
                <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noMatch')}</p>
              ) : (
                <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
                  {filteredScanned.map(sk => (
                    <SyncSkillCard
                      key={sk.path}
                      name={sk.name}
                      source={sk.source}
                      path={sk.path}
                      imported={sk.imported}
                      pushedAgents={(sk.pushedAgents ?? []).filter((agentName: string) => agentName !== selectedTarget)}
                      showImported={visibility.includes('imported')}
                      showPushedAgents={visibility.includes('pushedAgents')}
                      selected={pullState.selectedPaths.includes(sk.path)}
                      onToggle={() => setPullState(prev => ({
                        ...prev,
                        selectedPaths: toggleToolSkillsPullPath(prev.selectedPaths, sk.path),
                      }))}
                    />
                  ))}
                </div>
              )}
            </section>
          ) : showingBrowseView ? (
            <>
              <section>
                <div className="flex items-center gap-2 mb-4">
                  <ArrowUpToLine size={14} style={{ color: 'var(--color-success)' }} className="shrink-0" />
                  <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.pushPath')}</span>
                  {currentAgent?.pushDir
                    ? <span className="text-xs truncate" style={{ color: 'var(--text-muted)' }} title={currentAgent.pushDir}>{currentAgent.pushDir}</span>
                    : <span className="text-xs" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noPushDir')}</span>
                  }
                </div>
                {!currentAgent?.pushDir && pushSkills.length === 0 ? (
                  <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noPushDirDesc')}</p>
                ) : pushSkills.length === 0 ? (
                  <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noPushSkills')}</p>
                ) : filteredPushSkills.length === 0 ? (
                  <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noMatch')}</p>
                ) : (
                  <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
                    {filteredPushSkills.map(skill => (
                      <ToolSkillCard
                        key={skill.path}
                        agentTargetKey={selectedTarget}
                        name={skill.name}
                        path={skill.path}
                        source={skill.source}
                        imported={skill.imported}
                        pushedAgents={(skill.pushedAgents ?? []).filter((agentName: string) => agentName !== selectedTarget)}
                        showImported={visibility.includes('imported')}
                        showPushedAgents={visibility.includes('pushedAgents')}
                        canDelete
                        selectMode={selectMode}
                        selected={selectedPaths.has(skill.path)}
                        onToggleSelect={() => toggleSelectPath(skill.path)}
                        onDelete={() => void handleDelete(skill.path)}
                      />
                    ))}
                  </div>
                )}
              </section>

              <section>
                <div className="flex items-center gap-2 mb-4">
                  <ScanLine size={14} style={{ color: 'var(--accent-primary)' }} className="shrink-0" />
                  <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('toolSkills.scanPath')}</span>
                  {(currentAgent?.scanDirs?.length ?? 0) > 0 && (
                    <span className="text-xs truncate" style={{ color: 'var(--text-muted)' }} title={currentAgent?.scanDirs?.join(', ')}>
                      {t('toolSkills.nDirs', { count: currentAgent?.scanDirs?.length ?? 0 })}
                    </span>
                  )}
                </div>
                <p className="mb-4 pl-5 text-xs" style={{ color: 'var(--text-muted)' }}>{t('toolSkills.scanPathHint')}</p>
                {scanOnlySkills.length === 0 ? (
                  <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noScanSkills')}</p>
                ) : filteredScanOnlySkills.length === 0 ? (
                  <p className="text-sm pl-5" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.noMatch')}</p>
                ) : (
                  <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
                    {filteredScanOnlySkills.map(skill => (
                      <ToolSkillCard
                        key={skill.path}
                        agentTargetKey={selectedTarget}
                        name={skill.name}
                        path={skill.path}
                        source={skill.source}
                        imported={skill.imported}
                        pushedAgents={(skill.pushedAgents ?? []).filter((agentName: string) => agentName !== selectedTarget)}
                        showImported={visibility.includes('imported')}
                        showPushedAgents={visibility.includes('pushedAgents')}
                        canDelete={false}
                        selectMode={false}
                        selected={false}
                        onToggleSelect={() => {}}
                        onDelete={() => {}}
                      />
                    ))}
                  </div>
                )}
              </section>
            </>
          ) : null}
        </div>
      </div>

      <ConflictDialog
        conflicts={pullConflicts}
        labelForConflict={(path) => scanned.find((item: any) => item.path === path)?.name ?? path}
        onOverwrite={async (path) => {
          await PullFromAgentForce(selectedTarget, [path], pullState.targetCategory)
          setPullConflicts(prev => prev.filter(conflict => conflict !== path))
        }}
        onSkip={(path) => setPullConflicts(prev => prev.filter(conflict => conflict !== path))}
        onDone={() => {
          setPullDone(true)
          exitPullMode()
          void loadAgentView(selectedTarget)
        }}
      />

      <GlassDialog
        open={mcpRemoveTarget !== null}
        onOpenChange={(open, details) => {
          if (open) return
          // Remove keeps the pane open until it succeeds; a failure surfaces in the panel behind.
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setMcpRemoveTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(26.25rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertCircle style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('toolSkills.confirmRemoveMcpTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {t('toolSkills.confirmRemoveMcpDesc', { agent: selectedTarget, name: mcpRemoveTarget ?? '' })}
          </GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setMcpRemoveTarget(null)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              onClick={() => void confirmRemoveAgentMcpServer()}
              disabled={Boolean(mcpActionBusy)}
            >
              {t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      <GlassDialog
        open={subagentDetailTarget !== null}
        onOpenChange={next => { if (!next) setSubagentDetailTarget(null) }}
      >
        <GlassDialogContent className="w-[min(560px,calc(100%-2rem))]">
          {subagentDetailTarget && (
            <>
              <GlassDialogTitle>
                {subagentDetailTarget.emoji ? `${subagentDetailTarget.emoji} ` : ''}{subagentDetailTarget.displayName || subagentDetailTarget.name}
              </GlassDialogTitle>
              <GlassDialogDescription>
                {subagentDetailTarget.filePath}
              </GlassDialogDescription>
              {subagentDetailTarget.description && (
                <p className="text-xs opacity-80">{subagentDetailTarget.description}</p>
              )}
              {subagentDetailTarget.vibe && (
                <p className="text-xs italic opacity-60">{subagentDetailTarget.vibe}</p>
              )}
              <div
                className="min-h-0 rounded-xl px-3 py-2 max-h-80 overflow-y-auto"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                <pre className="text-[11px] whitespace-pre-wrap break-all" style={{ color: 'var(--text-secondary)' }}>
                  {subagentDetailTarget.content || t('toolSkills.emptyContent')}
                </pre>
              </div>
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => { openOrCopyPath(subagentDetailTarget.filePath) }}>
                  {t('toolSkills.openFile')}
                </GlassDialogClose>
                <GlassDialogClose variant="solid" onClick={() => setSubagentDetailTarget(null)}>
                  {t('common.close')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      <GlassDialog
        open={subagentRemoveTarget !== null}
        onOpenChange={(open, details) => {
          if (open) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setSubagentRemoveTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(26.25rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertCircle style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('toolSkills.confirmRemoveSubagentTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {t('toolSkills.confirmRemoveSubagentDesc', {
              agent: selectedTarget,
              name: subagentRemoveTarget?.displayName || subagentRemoveTarget?.name || '',
            })}
          </GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setSubagentRemoveTarget(null)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              onClick={() => void confirmRemoveAgentSubagent()}
              disabled={Boolean(subagentActionBusy)}
            >
              {t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
      <RemoteHostDialog
        open={hostDialogOpen}
        hostId={editingHostId}
        onClose={() => setHostDialogOpen(false)}
        onSaved={() => { void loadRemoteHosts() }}
      />
      <VaultDialog
        open={vaultDialogOpen}
        mode={vaultDialogMode}
        onOpenChange={(nextOpen) => {
          setVaultDialogOpen(nextOpen)
          if (!nextOpen) setPendingConnectHostId(null)
        }}
        onStatusChange={(next) => {
          if (next.unlocked && pendingConnectHostId) {
            const targetId = pendingConnectHostId
            setPendingConnectHostId(null)
            void handleConnectHost(targetId)
          }
        }}
      />
    </div>
  )
}

interface ToolSkillCardProps {
  agentTargetKey?: string
  name: string
  path: string
  source?: string
  imported?: boolean
  pushedAgents?: string[]
  showImported: boolean
  showPushedAgents: boolean
  canDelete: boolean
  selectMode: boolean
  selected: boolean
  onToggleSelect: () => void
  onDelete: () => void
}

function ToolSkillCard({
  agentTargetKey = '',
  name,
  path,
  source,
  imported,
  pushedAgents = [],
  showImported,
  showPushedAgents,
  canDelete,
  selectMode,
  selected,
  onToggleSelect,
  onDelete,
}: ToolSkillCardProps) {
  const { t } = useLanguage()
  const cardRef = useRef<HTMLDivElement>(null)
  const hoverTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [hoveredRect, setHoveredRect] = useState<DOMRect | null>(null)
  const [meta, setMeta] = useState<any | null>(null)
  const [copied, setCopied] = useState(false)

  const sourceLabel = source === 'github'
    ? t('common.sourceGitHub')
    : source === 'manual'
      ? t('common.sourceManual')
      : source === 'git'
        ? t('common.sourceGit')
        : source

  const handleMouseEnter = () => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    hoverTimer.current = setTimeout(async () => {
      if (!cardRef.current) return
      setHoveredRect(cardRef.current.getBoundingClientRect())
      setMeta(null)
      if (isRemoteTargetKey(agentTargetKey)) {
        setMeta({})
        return
      }
      try {
        const nextMeta = await GetSkillMetaByPath(path)
        setMeta(nextMeta ?? {})
      } catch {
        setMeta({})
      }
    }, 300)
  }

  const handleMouseLeave = () => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current)
    setHoveredRect(null)
    setMeta(null)
  }

  const handleOpen = (event: ReactMouseEvent<HTMLButtonElement>) => {
    event.stopPropagation()
    if (isRemoteTargetKey(agentTargetKey)) {
      void copyTextToClipboard(path).then(() => toast.success(t('remoteHosts.pathCopied')))
      return
    }
    void shell.OpenPath(path)
  }

  const handleCopy = async (event: ReactMouseEvent<HTMLButtonElement>) => {
    event.stopPropagation()
    try {
      const content = await ReadAgentSkillFile(agentTargetKey, path)
      await copyTextToClipboard(content)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // ignore clipboard failures on hover actions
    }
  }

  const handleClick = () => {
    if (selectMode && canDelete) onToggleSelect()
  }

  return (
    <>
      <div
        ref={cardRef}
        onClick={handleClick}
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
        className={`card-base relative p-4 group ${selectMode && canDelete ? 'cursor-pointer' : 'cursor-default'}`}
        style={selected ? {
          background: 'var(--accent-glow)',
          borderColor: 'var(--border-accent)',
          boxShadow: 'var(--glow-accent-sm)',
        } : undefined}
      >
        {selectMode && canDelete && (
          <div className="absolute top-2 left-2 z-10">
            <div
              className="w-4 h-4 rounded border-2 flex items-center justify-center transition-all duration-150"
              style={selected ? {
                background: 'var(--accent-secondary)',
                borderColor: 'var(--accent-secondary)',
                boxShadow: 'var(--glow-accent-sm)',
              } : {
                borderColor: 'var(--text-muted)',
                background: 'var(--bg-elevated)',
              }}
            >
              {selected && (
                <svg className="w-3 h-3 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={3}>
                  <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
                </svg>
              )}
            </div>
          </div>
        )}

        {!selectMode && (
          <div className="absolute top-2 right-2 flex items-center gap-0.5 z-10 opacity-0 group-hover:opacity-100 transition-opacity">
            <button
              onClick={(event) => void handleCopy(event)}
              title={t('toolSkills.copySkill')}
              className="p-1 rounded transition-colors"
              style={{ color: 'var(--text-muted)' }}
            >
              {copied ? <Check size={13} style={{ color: 'var(--color-success)' }} /> : <Copy size={13} />}
            </button>
            <button
              onClick={handleOpen}
              title={t('toolSkills.openDir')}
              className="p-1 rounded transition-colors"
              style={{ color: 'var(--text-muted)' }}
            >
              <FolderOpenDot size={13} />
            </button>
          </div>
        )}

        <SkillStatusStrip
          className={`${selectMode && canDelete ? 'pl-5' : ''} pr-12`}
          badges={[
            ...(sourceLabel ? [{
              key: `source:${sourceLabel}`,
              label: sourceLabel,
              tone: source === 'github' ? ('accent' as const) : ('muted' as const),
            }] : []),
            ...(showImported && imported ? [{
              key: 'imported',
              label: t('common.imported'),
              tone: 'success' as const,
            }] : []),
          ]}
          pushedAgents={showPushedAgents ? pushedAgents : []}
        />

        <p
          className={`mt-1 min-h-[2.75rem] font-medium text-sm leading-snug line-clamp-2 ${selectMode && canDelete ? 'pl-5' : ''} ${!selectMode ? 'pr-5' : ''}`}
          style={{ color: 'var(--text-primary)' }}
        >
          {name}
        </p>

        {!selectMode && canDelete && (
          <div className="mt-3 flex opacity-0 group-hover:opacity-100 transition-opacity">
            <button
              onClick={(event) => {
                event.stopPropagation()
                onDelete()
              }}
              className="text-xs ml-auto transition-colors"
              style={{ color: 'var(--color-error)' }}
            >
              {t('toolSkills.delete')}
            </button>
          </div>
        )}

        {!canDelete && (
          <div className="mt-3 flex">
            <span className="text-xs ml-auto" style={{ color: 'var(--text-disabled)' }}>{t('toolSkills.readOnly')}</span>
          </div>
        )}
      </div>

      {hoveredRect && (
        <SkillTooltip skill={{ Name: name, Source: source }} meta={meta} anchorRect={hoveredRect} />
      )}
    </>
  )
}

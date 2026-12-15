import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  AlertTriangle,
  ArrowUpFromLine,
  Check,
  CheckSquare,
  Download,
  Eye,
  EyeOff,
  FileCode2,
  KeyRound,
  Lock,
  Plug,
  Plus,
  Power,
  RefreshCw,
  Share2,
  Trash2,
  Unlock,
} from 'lucide-react'
import { AgentSyncPanel } from '../components/AgentSyncPanel'
import SkillListControls from '../components/SkillListControls'
import {
  collapseAgentSyncPanelOnScroll,
  createAgentSyncPanelState,
  syncAgentSyncPanelForBatchMode,
  toggleAgentSyncPanel,
} from '../lib/agentSyncPanelState'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { GlassButton, GlassButtonGroup, GlassButtonGroupItem, GlassTabs } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { toast } from '@/components/liquid-glass/glass-toast'
import { ToolIcon } from '../config/toolIcons'
import { useLanguage } from '../contexts/LanguageContext'
import {
  formatTargetLabel,
  groupTargetsByHost,
  isRemoteTargetKey,
  parseTargetKey,
} from '../lib/remoteHosts'
import {
  BatchSaveMCPServers,
  DeleteMCPServer,
  GetMCPServerDetail,
  ImportMCPFromAgents,
  ListMCPPushTargets,
  ListMCPServers,
  ParseMCPJSONSnippet,
  PreviewPushMCPServers,
  PushMCPServers,
  SaveMCPPushConfig,
  SaveMCPServer,
  ScanAllAgentMCPServers,
  SetMCPServerEnabled,
  SyncMCPTarget,
  UpdateMCPServerAgents,
} from '../lib/backend'
import {
  canStartMCPBatchPush,
  filterAndSortMCPServers,
  formatMCPMissingSecretKeys,
  selectAllReadyVisibleServers,
  toggleBatchReadyServer,
  type MCPServerCardItem,
} from '../lib/mcpState'
import type { SkillSortOrder } from '../lib/skillList'
import { readListCache, loadListData } from '../lib/listDataCache'

type KeyValueRow = {
  key: string
  value: string
  secret: boolean
  revealed?: boolean
}

type EditorDraft = {
  originalName: string
  name: string
  description: string
  enabled: boolean
  transport: 'stdio' | 'http' | 'sse'
  command: string
  argsText: string
  url: string
  envRows: KeyValueRow[]
  headerRows: KeyValueRow[]
}

type TargetStatusItem = {
  agentName: string
  displayName?: string
  agentKind?: string
  hostId?: string
  hostName?: string
  isLocal?: boolean
  hostState?: string
  mcpConfigPath: string
  custom: boolean
  mode: 'merge' | 'takeover' | string
  autoPush: boolean
  status: 'synced' | 'pendingPush' | 'pendingSecrets' | 'neverPushed' | string
  managedCount: number
}

type ParsedCandidateState = {
  selected: boolean
  existingInLibrary: boolean
  name: string
  description: string
  transport: 'stdio' | 'http' | 'sse'
  command: string
  args: string[]
  url: string
  envRows: KeyValueRow[]
  headerRows: KeyValueRow[]
}

type ScannedCandidateState = {
  id: string
  selected: boolean
  agentName: string
  name: string
  transport: string
  command?: string
  args?: string[]
  url?: string
  existingInLibrary: boolean
  managed: boolean
  envKeys: { key: string; secret: boolean; hasValue: boolean }[]
  headerKeys: { key: string; secret: boolean; hasValue: boolean }[]
}

type PushConflictItem = {
  agentName: string
  serverName: string
}

function createEmptyDraft(): EditorDraft {
  return {
    originalName: '',
    name: '',
    description: '',
    enabled: true,
    transport: 'stdio',
    command: '',
    argsText: '',
    url: '',
    envRows: [],
    headerRows: [],
  }
}

function isLikelySecretKeyName(key: string): boolean {
  const words = key
    .trim()
    .replace(/([a-z])([A-Z])/g, '$1_$2')
    .toUpperCase()
    .split(/[^A-Z0-9]+/)
    .filter(Boolean)
  const secretWords = new Set([
    'TOKEN', 'TOKENS', 'SECRET', 'SECRETS', 'KEY', 'APIKEY',
    'PASSWORD', 'PASSWD', 'PWD', 'CREDENTIAL', 'CREDENTIALS',
    'AUTH', 'AUTHORIZATION', 'OAUTH', 'BEARER', 'COOKIE', 'SESSION', 'PAT', 'PRIVATE',
  ])
  return words.some(w => secretWords.has(w))
}

type MCPListData = {
  servers: MCPServerCardItem[]
  targets: TargetStatusItem[]
}

const MCP_LIST_CACHE_KEY = 'mcp.list'

export default function MCP() {
  const { t } = useLanguage()
  const cachedList = readListCache<MCPListData>(MCP_LIST_CACHE_KEY)
  const [servers, setServers] = useState<MCPServerCardItem[]>(cachedList?.servers ?? [])
  const [targets, setTargets] = useState<TargetStatusItem[]>(cachedList?.targets ?? [])
  const [loading, setLoading] = useState(!cachedList)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')

  // Batch push inline mode
  const [batchMode, setBatchMode] = useState(false)
  const [selectedServers, setSelectedServers] = useState<string[]>([])
  const [selectedAgents, setSelectedAgents] = useState<string[]>([])
  const [batchPushMode, setBatchPushMode] = useState<'merge' | 'takeover'>('merge')
  const [pushing, setPushing] = useState(false)
  const [agentPanelState, setAgentPanelState] = useState(createAgentSyncPanelState)

  // Editor drawer
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [draft, setDraft] = useState<EditorDraft>(createEmptyDraft())
  const [drawerSaving, setDrawerSaving] = useState(false)
  const [drawerError, setDrawerError] = useState('')

  // Single-card distribution modal
  const [distTargetServer, setDistTargetServer] = useState<MCPServerCardItem | null>(null)
  const [distSelectedAgents, setDistSelectedAgents] = useState<string[]>([])
  const [distSaving, setDistSaving] = useState(false)
  const [distError, setDistError] = useState('')

  // Conflict modal (shared by batch push and single-card distribute)
  const [pendingConflicts, setPendingConflicts] = useState<{
    kind: 'batch' | 'single'
    conflicts: PushConflictItem[]
    serverName?: string
    agentNames?: string[]
  } | null>(null)

  // Delete confirmation modal
  const [deleteTarget, setDeleteTarget] = useState<MCPServerCardItem | null>(null)
  const [deleteAlsoAgents, setDeleteAlsoAgents] = useState(true)
  const [deleting, setDeleting] = useState(false)

  // Paste JSON modal
  const [pasteOpen, setPasteOpen] = useState(false)
  const [rawSnippet, setRawSnippet] = useState('')
  const [parsedItems, setParsedItems] = useState<ParsedCandidateState[]>([])
  const [pasteOverwrite, setPasteOverwrite] = useState(false)
  const [pasteError, setPasteError] = useState('')
  const [pasteBusy, setPasteBusy] = useState(false)

  // Scan local agents modal
  const [scanOpen, setScanOpen] = useState(false)
  const [scannedItems, setScannedItems] = useState<ScannedCandidateState[]>([])
  const [scanAdoptManaged, setScanAdoptManaged] = useState(true)
  const [scanOverwrite, setScanOverwrite] = useState(false)
  const [scanBusy, setScanBusy] = useState(false)
  const [scanError, setScanError] = useState('')

  const showBanner = useCallback((tone: 'success' | 'error', text: string) => {
    if (tone === 'success') {
      toast.success(text)
    } else {
      toast.error(text)
    }
  }, [])

  const reloadAll = useCallback(async (options?: { silent?: boolean }) => {
    if (!options?.silent) setLoading(true)
    try {
      const { data, stale } = await loadListData(MCP_LIST_CACHE_KEY, async () => {
        const [srvList, targetList] = await Promise.all([
          ListMCPServers(),
          ListMCPPushTargets(),
        ])
        return {
          servers: (srvList ?? []) as MCPServerCardItem[],
          targets: (targetList ?? []) as TargetStatusItem[],
        }
      })
      if (!stale) {
        setServers(data.servers)
        setTargets(data.targets)
      }
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    } finally {
      if (!options?.silent) setLoading(false)
    }
  }, [showBanner])

  useEffect(() => {
    void reloadAll(cachedList ? { silent: true } : undefined)
    // cachedList is read once at mount to pick silent vs. full load
  }, [reloadAll])

  const visibleServers = useMemo(
    () => filterAndSortMCPServers(servers, search, sortOrder),
    [servers, search, sortOrder],
  )

  const serversByName = useMemo(() => {
    const m = new Map<string, MCPServerCardItem>()
    for (const srv of servers) m.set(srv.name, srv)
    return m
  }, [servers])

  const allReadyVisibleNames = useMemo(
    () => selectAllReadyVisibleServers(visibleServers),
    [visibleServers],
  )
  const allReadySelected =
    allReadyVisibleNames.length > 0 &&
    allReadyVisibleNames.every(name => selectedServers.includes(name))

  const batchCanPush = useMemo(
    () => canStartMCPBatchPush(selectedServers, selectedAgents, serversByName),
    [selectedServers, selectedAgents, serversByName],
  )
  const enabledAutoSyncCount = useMemo(
    () => targets.filter(target => target.autoPush).length,
    [targets],
  )

  const hostNameById = useMemo(() => {
    const map = new Map<string, string>()
    for (const target of targets) {
      if (target.hostId && target.hostName) {
        map.set(target.hostId, target.hostName)
      }
    }
    return map
  }, [targets])

  const formatTargetDisplay = useCallback(
    (targetKey: string) => {
      const target = targets.find(item => item.agentName === targetKey)
      if (target) {
        const ref = parseTargetKey(target.agentName)
        const isLocal = target.isLocal ?? ref.isLocal
        const agentLabel = target.displayName || ref.agentName || target.agentName
        if (isLocal) return agentLabel
        const hostLabel = target.hostName || hostNameById.get(target.hostId || ref.hostId) || ref.hostId
        return `${hostLabel} / ${agentLabel}`
      }
      return formatTargetLabel(targetKey, hostNameById)
    },
    [hostNameById, targets],
  )

  const groupedTargets = useMemo(
    () => groupTargetsByHost(targets, t('remoteHosts.localHost')),
    [targets, t],
  )
  const showTargetHostHeaders = useMemo(
    () => groupedTargets.some(group => !group.isLocal),
    [groupedTargets],
  )

  useEffect(() => {
    setAgentPanelState(prev => syncAgentSyncPanelForBatchMode(prev, batchMode))
  }, [batchMode])

  // ── Editor Drawer ──────────────────────────────────────────────────────────

  const openCreateDrawer = () => {
    setDraft(createEmptyDraft())
    setDrawerError('')
    setDrawerOpen(true)
  }

  const openEditDrawer = async (name: string) => {
    setDrawerError('')
    try {
      const detail = await GetMCPServerDetail(name)
      setDraft({
        originalName: detail.originalName || detail.name,
        name: detail.name,
        description: detail.description ?? '',
        enabled: Boolean(detail.enabled),
        transport: (detail.transport || 'stdio') as 'stdio' | 'http' | 'sse',
        command: detail.command ?? '',
        argsText: Array.isArray(detail.args) ? detail.args.join('\n') : '',
        url: detail.url ?? '',
        envRows: (detail.envEntries ?? []).map((e: any) => ({
          key: e.key,
          value: e.value ?? '',
          secret: Boolean(e.secret),
          revealed: false,
        })),
        headerRows: (detail.headerEntries ?? []).map((e: any) => ({
          key: e.key,
          value: e.value ?? '',
          secret: Boolean(e.secret),
          revealed: false,
        })),
      })
      setDrawerOpen(true)
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    }
  }

  const handleSaveDraft = async () => {
    setDrawerSaving(true)
    setDrawerError('')
    try {
      const args = draft.argsText
        .split('\n')
        .map(line => line.trim())
        .filter(line => line.length > 0)

      await SaveMCPServer({
        originalName: draft.originalName,
        name: draft.name.trim(),
        description: draft.description.trim(),
        enabled: draft.enabled,
        transport: draft.transport,
        command: draft.command.trim(),
        args,
        url: draft.url.trim(),
        envEntries: draft.envRows
          .filter(r => r.key.trim() !== '')
          .map(r => ({ key: r.key.trim(), value: r.value, secret: r.secret })),
        headerEntries: draft.headerRows
          .filter(r => r.key.trim() !== '')
          .map(r => ({ key: r.key.trim(), value: r.value, secret: r.secret })),
        allowOverwrite: false,
      })
      setDrawerOpen(false)
      await reloadAll()
    } catch (err: any) {
      setDrawerError(String(err?.message ?? err))
    } finally {
      setDrawerSaving(false)
    }
  }

  const handleToggleEnabled = async (srv: MCPServerCardItem) => {
    try {
      await SetMCPServerEnabled(srv.name, !srv.enabled)
      await reloadAll()
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    }
  }

  // ── Auto-Sync Config ───────────────────────────────────────────────────────

  const handleAutoSyncChange = async (agentName: string, choice: 'off' | 'merge' | 'takeover') => {
    try {
      if (choice === 'off') {
        const current = targets.find(item => item.agentName === agentName)
        await SaveMCPPushConfig(agentName, current?.mode || 'merge', false)
      } else {
        await SaveMCPPushConfig(agentName, choice, true)
      }
      await reloadAll()
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    }
  }

  const handleSyncTarget = async (agentName: string) => {
    try {
      const res = await SyncMCPTarget(agentName)
      if (res && !res.success) {
        showBanner('error', `${formatTargetDisplay(agentName)}: ${res.error || 'sync failed'}`)
      } else {
        showBanner('success', t('mcp.syncTargetSuccess', { agent: formatTargetDisplay(agentName) }))
      }
      await reloadAll()
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    }
  }

  // ── Batch Push ─────────────────────────────────────────────────────────────

  const enterBatchMode = () => {
    setBatchMode(true)
    setSelectedServers(selectAllReadyVisibleServers(visibleServers.filter(s => s.enabled)))
    const manualAgents = targets.filter(item => !item.autoPush).map(item => item.agentName)
    setSelectedAgents(manualAgents.length > 0 ? manualAgents : targets.map(item => item.agentName))
  }

  const exitBatchMode = () => {
    setBatchMode(false)
    setSelectedServers([])
    setSelectedAgents([])
  }

  const executeBatchPush = async (forceAll: boolean) => {
    setPushing(true)
    try {
      const results = await PushMCPServers({
        serverNames: selectedServers,
        agentNames: selectedAgents,
        mode: batchPushMode,
        forceAll,
      })
      const failed = (results ?? []).filter((r: any) => !r.success)
      if (failed.length > 0) {
        showBanner('error', failed.map((f: any) => `${formatTargetDisplay(f.agentName)}: ${f.error}`).join('; '))
      } else {
        showBanner('success', t('mcp.pushSuccess'))
      }
      setPendingConflicts(null)
      exitBatchMode()
      await reloadAll()
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    } finally {
      setPushing(false)
    }
  }

  const handleStartBatchPush = async () => {
    if (!batchCanPush || pushing) return
    setPushing(true)
    try {
      const preview = await PreviewPushMCPServers({
        serverNames: selectedServers,
        agentNames: selectedAgents,
        mode: batchPushMode,
      })
      const conflicts = (preview?.conflicts ?? []) as PushConflictItem[]
      if (conflicts.length > 0 && batchPushMode === 'merge') {
        setPendingConflicts({ kind: 'batch', conflicts })
        setPushing(false)
        return
      }
      await executeBatchPush(false)
    } catch (err: any) {
      setPushing(false)
      showBanner('error', String(err?.message ?? err))
    }
  }

  // ── Single-Card Distribution ───────────────────────────────────────────────

  const openDistributeDialog = (srv: MCPServerCardItem) => {
    setDistTargetServer(srv)
    setDistSelectedAgents([...(srv.pushedAgents ?? [])])
    setDistError('')
  }

  const submitSingleDistribution = async (serverName: string, agentNames: string[], force: boolean) => {
    setDistSaving(true)
    setDistError('')
    try {
      const res = await UpdateMCPServerAgents(serverName, agentNames, force)
      const conflicts = (res?.conflicts ?? []) as PushConflictItem[]
      if (conflicts.length > 0 && !force) {
        setPendingConflicts({
          kind: 'single',
          conflicts,
          serverName,
          agentNames,
        })
        setDistSaving(false)
        return
      }
      const failed = (res?.results ?? []).filter((r: any) => !r.success)
      if (failed.length > 0) {
        setDistError(failed.map((f: any) => `${formatTargetDisplay(f.agentName)}: ${f.error}`).join('; '))
        setDistSaving(false)
        return
      }
      setPendingConflicts(null)
      setDistTargetServer(null)
      showBanner('success', t('mcp.pushSuccess'))
      await reloadAll()
    } catch (err: any) {
      setDistError(String(err?.message ?? err))
    } finally {
      setDistSaving(false)
    }
  }

  // ── Delete ─────────────────────────────────────────────────────────────────

  const confirmDelete = async () => {
    if (!deleteTarget || deleting) return
    setDeleting(true)
    try {
      await DeleteMCPServer(deleteTarget.name, deleteAlsoAgents)
      if (drawerOpen && draft.originalName === deleteTarget.name) {
        setDrawerOpen(false)
      }
      setDeleteTarget(null)
      await reloadAll()
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    } finally {
      setDeleting(false)
    }
  }

  // ── Paste JSON Modal ───────────────────────────────────────────────────────

  const openPasteDialog = () => {
    setRawSnippet('')
    setParsedItems([])
    setPasteOverwrite(false)
    setPasteError('')
    setPasteOpen(true)
  }

  const handleParseSnippet = async () => {
    setPasteBusy(true)
    setPasteError('')
    try {
      const candidates = await ParseMCPJSONSnippet(rawSnippet)
      setParsedItems(
        (candidates ?? []).map((item: any) => ({
          selected: !item.existingInLibrary || pasteOverwrite,
          existingInLibrary: Boolean(item.existingInLibrary),
          name: item.detail.name,
          description: item.detail.description ?? '',
          transport: (item.detail.transport || 'stdio') as 'stdio' | 'http' | 'sse',
          command: item.detail.command ?? '',
          args: item.detail.args ?? [],
          url: item.detail.url ?? '',
          envRows: (item.detail.envEntries ?? []).map((e: any) => ({
            key: e.key,
            value: e.value ?? '',
            secret: Boolean(e.secret),
          })),
          headerRows: (item.detail.headerEntries ?? []).map((e: any) => ({
            key: e.key,
            value: e.value ?? '',
            secret: Boolean(e.secret),
          })),
        })),
      )
    } catch (err: any) {
      setPasteError(String(err?.message ?? err))
    } finally {
      setPasteBusy(false)
    }
  }

  const handleImportParsed = async () => {
    const chosen = parsedItems.filter(item => item.selected && item.name.trim() !== '')
    if (chosen.length === 0) return
    setPasteBusy(true)
    setPasteError('')
    try {
      const payload = chosen.map(item => ({
        originalName: '',
        name: item.name.trim(),
        description: item.description.trim(),
        enabled: true,
        transport: item.transport,
        command: item.command,
        args: item.args,
        url: item.url,
        envEntries: item.envRows.map(r => ({ key: r.key, value: r.value, secret: r.secret })),
        headerEntries: item.headerRows.map(r => ({ key: r.key, value: r.value, secret: r.secret })),
        allowOverwrite: pasteOverwrite,
      }))
      const res = await BatchSaveMCPServers(payload)
      setPasteOpen(false)
      showBanner('success', t('mcp.importSuccess', { count: res?.imported ?? chosen.length }))
      await reloadAll()
    } catch (err: any) {
      setPasteError(String(err?.message ?? err))
    } finally {
      setPasteBusy(false)
    }
  }

  // ── Scan Agents Modal ──────────────────────────────────────────────────────

  const openScanDialog = async () => {
    setScanOpen(true)
    setScanBusy(true)
    setScanError('')
    setScannedItems([])
    try {
      const discovered = await ScanAllAgentMCPServers()
      const seenNames = new Set<string>()
      setScannedItems(
        (discovered ?? []).map((d: any, index: number) => {
          const autoSelect = !d.existingInLibrary && !seenNames.has(d.name)
          if (autoSelect) seenNames.add(d.name)
          return {
            id: `${d.agentName}:${d.name}:${index}`,
            selected: autoSelect,
            agentName: d.agentName,
            name: d.name,
            transport: d.transport,
            command: d.command,
            args: d.args ?? [],
            url: d.url,
            existingInLibrary: Boolean(d.existingInLibrary),
            managed: Boolean(d.managed),
            envKeys: (d.envKeys ?? []).map((k: any) => ({
              key: k.key,
              secret: Boolean(k.likelySecret),
              hasValue: Boolean(k.hasValue),
            })),
            headerKeys: (d.headerKeys ?? []).map((k: any) => ({
              key: k.key,
              secret: Boolean(k.likelySecret),
              hasValue: Boolean(k.hasValue),
            })),
          }
        }),
      )
    } catch (err: any) {
      setScanError(String(err?.message ?? err))
    } finally {
      setScanBusy(false)
    }
  }

  const handleImportScanned = async () => {
    const chosen = scannedItems.filter(i => i.selected)
    if (chosen.length === 0) return
    setScanBusy(true)
    setScanError('')
    try {
      const res = await ImportMCPFromAgents({
        overwrite: scanOverwrite,
        items: chosen.map(item => ({
          agentName: item.agentName,
          serverName: item.name,
          targetName: item.name,
          secretEnvKeys: item.envKeys.filter(k => k.secret).map(k => k.key),
          secretHeaderKeys: item.headerKeys.filter(k => k.secret).map(k => k.key),
          adoptAsManaged: scanAdoptManaged,
        })),
      })
      setScanOpen(false)
      showBanner('success', t('mcp.importSuccess', { count: res?.imported ?? 0 }))
      await reloadAll()
    } catch (err: any) {
      setScanError(String(err?.message ?? err))
    } finally {
      setScanBusy(false)
    }
  }

  const renderSyncStatusBadge = (target: TargetStatusItem) => {
    switch (target.status) {
      case 'synced':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'rgba(52,211,153,0.14)', color: 'var(--color-success)' }}>
            ✓ {t('mcp.statusSynced', { count: target.managedCount })}
          </span>
        )
      case 'idle':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
            {t('mcp.statusIdle')}
          </span>
        )
      case 'manual':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'var(--bg-surface)', color: 'var(--text-secondary)' }}>
            {t('mcp.statusManual', { count: target.managedCount })}
          </span>
        )
      case 'pendingSecrets':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'rgba(251,191,36,0.16)', color: 'var(--color-warning)' }}>
            🔒 {t('mcp.statusPendingSecrets')}
          </span>
        )
      case 'pendingPush':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'rgba(251,191,36,0.14)', color: 'var(--color-warning)' }}>
            ⚠ {t('mcp.statusPending')}
          </span>
        )
      default:
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
            {t('mcp.statusNeverPushed')}
          </span>
        )
    }
  }

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Header & Toolbar */}
      <div className="px-6 py-4 space-y-3" style={{ borderBottom: '1px solid var(--border-base)' }}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
              <Plug size={18} style={{ color: 'var(--accent-primary)' }} />
              {t('mcp.title')}
            </h2>
            <p className="text-xs mt-0.5" style={{ color: 'var(--text-muted)' }}>
              {t('mcp.subtitle')}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {batchMode ? (
              <>
                <GlassButton
                  size="md"
                  icon={<CheckSquare />}
                  iconPosition="start"
                  onClick={() =>
                    setSelectedServers(allReadySelected ? [] : allReadyVisibleNames)
                  }
                  disabled={allReadyVisibleNames.length === 0}
                >
                  {allReadySelected ? t('mcp.deselectAll') : t('mcp.selectAllReady')}
                </GlassButton>
                <GlassButton
                  size="md"
                  material="tinted"
                  className="bg-[var(--btn-primary-bg)] text-white"
                  icon={pushing ? <RefreshCw className="animate-spin" /> : <ArrowUpFromLine />}
                  iconPosition="start"
                  onClick={() => void handleStartBatchPush()}
                  disabled={!batchCanPush || pushing}
                >
                  {t('mcp.startPush', { count: selectedServers.length })}
                </GlassButton>
                <GlassButton size="md" onClick={exitBatchMode}>
                  {t('common.cancel')}
                </GlassButton>
              </>
            ) : (
              <>
                <GlassButton
                  size="md"
                  icon={<FileCode2 />}
                  iconPosition="start"
                  onClick={openPasteDialog}
                >
                  {t('mcp.pasteJson')}
                </GlassButton>
                <GlassButton
                  size="md"
                  icon={<Download />}
                  iconPosition="start"
                  onClick={() => void openScanDialog()}
                >
                  {t('mcp.importFromAgent')}
                </GlassButton>
                <GlassButton
                  size="md"
                  icon={<ArrowUpFromLine />}
                  iconPosition="start"
                  onClick={enterBatchMode}
                  disabled={servers.length === 0 || targets.length === 0}
                >
                  {t('mcp.batchPush')}
                </GlassButton>
                <GlassButton
                  size="md"
                  material="tinted"
                  className="bg-[var(--btn-primary-bg)] text-white"
                  icon={<Plus />}
                  iconPosition="start"
                  onClick={openCreateDrawer}
                >
                  {t('mcp.newServer')}
                </GlassButton>
              </>
            )}
          </div>
        </div>

        <SkillListControls
          search={search}
          onSearchChange={setSearch}
          sortOrder={sortOrder}
          onSortOrderChange={setSortOrder}
          placeholder={t('mcp.searchPlaceholder')}
          resultLabel={t('mcp.showingCount', { count: visibleServers.length })}
        />

        {/* Auto-sync or Batch Target Panel */}
        <AgentSyncPanel
          title={batchMode ? t('mcp.batchTargetsTitle') : t('mcp.autoSyncTitle')}
          hint={
            batchMode
              ? t('mcp.batchHint', { servers: selectedServers.length, agents: selectedAgents.length })
              : t('mcp.autoSyncHint')
          }
          summary={
            !batchMode && targets.length > 0
              ? t('common.autoSyncSummary', { enabled: enabledAutoSyncCount, total: targets.length })
              : undefined
          }
          expanded={agentPanelState.expanded}
          onToggle={() => setAgentPanelState(prev => toggleAgentSyncPanel(prev, batchMode))}
          headerActions={
            batchMode ? (
              <div className="flex items-center gap-2 text-xs">
                <span style={{ color: 'var(--text-muted)' }}>{t('mcp.pushModeLabel')}:</span>
                <GlassTabs
                  aria-label={t('mcp.pushModeLabel')}
                  size="md"
                  value={batchPushMode}
                  onValueChange={value => setBatchPushMode(value as 'merge' | 'takeover')}
                  highlightClassName="bg-[var(--bg-elevated)]"
                  options={[
                    { value: 'merge', label: t('mcp.pushModeMerge') },
                    { value: 'takeover', label: t('mcp.pushModeTakeover') },
                  ]}
                />
              </div>
            ) : undefined
          }
        >
          {batchMode ? (
            targets.length === 0 ? (
              <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('mcp.noTargets')}</p>
            ) : (
              <div className="flex flex-col gap-3">
                {groupedTargets.map(group => (
                  <div key={group.hostId} className="flex flex-col gap-1.5">
                    {showTargetHostHeaders && (
                      <div className="flex items-center gap-1.5 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                        <span>{group.hostName}</span>
                        {!group.isLocal && (
                          <span
                            className="inline-block w-1.5 h-1.5 rounded-full"
                            style={{ background: group.hostState === 'connected' ? 'var(--color-success)' : 'var(--text-muted)' }}
                          />
                        )}
                      </div>
                    )}
                    <div className="flex flex-wrap gap-2">
                      {group.items.map(target => {
                        const checked = selectedAgents.includes(target.agentName)
                        const label = target.displayName || parseTargetKey(target.agentName).agentName
                        return (
                          <button
                            key={target.agentName}
                            type="button"
                            onClick={() =>
                              setSelectedAgents(prev =>
                                checked ? prev.filter(n => n !== target.agentName) : [...prev, target.agentName],
                              )
                            }
                            className="flex items-center gap-2 px-3 py-1.5 rounded-xl text-xs transition-all"
                            style={checked ? {
                              background: 'var(--accent-glow)',
                              color: 'var(--accent-primary)',
                              border: '1px solid var(--border-accent)',
                            } : {
                              background: 'var(--bg-hover)',
                              color: 'var(--text-secondary)',
                              border: '1px solid var(--border-base)',
                            }}
                          >
                            <ToolIcon name={target.agentKind || target.agentName} size={18} />
                            <span>{label}</span>
                            {target.autoPush && (
                              <span className="text-[10px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
                                {t('mcp.batchAutoManagedTag')}
                              </span>
                            )}
                            {checked && <Check size={12} />}
                          </button>
                        )
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )
          ) : (
            targets.length === 0 ? (
              <p className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('mcp.noTargets')}</p>
            ) : (
              <div className="flex flex-col gap-3">
                {groupedTargets.map(group => (
                  <div key={group.hostId} className="flex flex-col gap-2">
                    {showTargetHostHeaders && (
                      <div className="flex items-center gap-1.5 text-[11px] font-medium px-1" style={{ color: 'var(--text-muted)' }}>
                        <span>{group.hostName}</span>
                        {!group.isLocal && (
                          <span
                            className="inline-block w-1.5 h-1.5 rounded-full"
                            style={{ background: group.hostState === 'connected' ? 'var(--color-success)' : 'var(--text-muted)' }}
                          />
                        )}
                      </div>
                    )}
                    {group.items.map(target => {
                      const currentChoice: 'off' | 'merge' | 'takeover' = !target.autoPush
                        ? 'off'
                        : target.mode === 'takeover'
                          ? 'takeover'
                          : 'merge'
                      const label = target.displayName || parseTargetKey(target.agentName).agentName
                      return (
                        <div
                          key={target.agentName}
                          className="flex flex-wrap items-center justify-between gap-3 rounded-xl px-3 py-2"
                          style={{ background: 'var(--bg-hover)' }}
                        >
                          <div className="flex items-center gap-2 min-w-0">
                            <ToolIcon name={target.agentKind || target.agentName} size={18} />
                            <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>
                              {label}
                            </span>
                            {renderSyncStatusBadge(target)}
                            {!target.autoPush && target.status === 'pendingPush' && (
                              <GlassButton
                                size="sm"
                                onClick={() => void handleSyncTarget(target.agentName)}
                              >
                                {t('mcp.syncTargetNow')}
                              </GlassButton>
                            )}
                          </div>
                          <GlassTabs
                            aria-label={`${t('mcp.autoSyncTitle')} (${formatTargetDisplay(target.agentName)})`}
                            size="md"
                            value={currentChoice}
                            onValueChange={value => void handleAutoSyncChange(target.agentName, value as 'off' | 'merge' | 'takeover')}
                            highlightClassName="bg-[var(--bg-elevated)]"
                            options={[
                              { value: 'off', label: t('mcp.modeOff') },
                              { value: 'merge', label: t('mcp.modeMerge') },
                              { value: 'takeover', label: t('mcp.modeTakeover') },
                            ]}
                          />
                        </div>
                      )
                    })}
                  </div>
                ))}
              </div>
            )
          )}
        </AgentSyncPanel>

      </div>

      {/* Main Grid */}
      <div
        className="flex-1 overflow-y-auto p-6"
        onScroll={e => setAgentPanelState(prev => collapseAgentSyncPanelOnScroll(prev, batchMode, e.currentTarget.scrollTop))}
      >
        {loading ? (
          <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
            {t('common.loading')}
          </div>
        ) : servers.length === 0 ? (
          <div
            className="rounded-2xl p-8 text-center space-y-2"
            style={{ background: 'var(--bg-surface)', border: '1px dashed var(--border-base)' }}
          >
            <Plug size={28} className="mx-auto mb-2" style={{ color: 'var(--accent-primary)' }} />
            <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('mcp.emptyTitle')}</p>
            <p className="text-xs max-w-lg mx-auto" style={{ color: 'var(--text-muted)' }}>{t('mcp.emptyHint')}</p>
          </div>
        ) : visibleServers.length === 0 ? (
          <div className="text-center py-12 text-sm" style={{ color: 'var(--text-muted)' }}>
            {t('mcp.noMatch')}
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
            {visibleServers.map(srv => {
              const selected = selectedServers.includes(srv.name)
              const hasAnySecrets =
                (srv.envKeys ?? []).some(k => k.secret) ||
                (srv.headerKeys ?? []).some(k => k.secret)
              const missingKeysStr = formatMCPMissingSecretKeys(srv.missingSecrets)
              const endpointSummary =
                srv.transport === 'stdio'
                  ? [srv.command, ...(srv.args ?? [])].filter(Boolean).join(' ')
                  : srv.url ?? ''
              const keyChips = srv.transport === 'stdio' ? (srv.envKeys ?? []) : (srv.headerKeys ?? [])

              return (
                <div
                  key={srv.name}
                  onClick={() => {
                    if (batchMode) {
                      if (!srv.readyToPush) return
                      setSelectedServers(prev => toggleBatchReadyServer(prev, srv))
                    } else {
                      void openEditDrawer(srv.name)
                    }
                  }}
                  className="card-base p-4 flex flex-col gap-3 cursor-pointer group relative"
                  style={batchMode && selected ? {
                    borderColor: 'var(--border-accent)',
                    boxShadow: 'var(--glow-accent-sm)',
                  } : !srv.enabled ? {
                    opacity: 0.72,
                  } : undefined}
                >
                  {/* Status Strip */}
                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span
                        className="px-2 py-0.5 rounded-md text-[10px] font-mono uppercase font-semibold"
                        style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)', border: '1px solid var(--border-base)' }}
                      >
                        {srv.transport}
                      </span>
                      <span
                        className="px-2 py-0.5 rounded-md text-[11px]"
                        style={srv.enabled ? {
                          background: 'rgba(52,211,153,0.12)',
                          color: 'var(--color-success)',
                        } : {
                          background: 'var(--bg-elevated)',
                          color: 'var(--text-muted)',
                        }}
                      >
                        {srv.enabled ? t('mcp.enabledBadge') : t('mcp.disabledBadge')}
                      </span>
                      {!srv.readyToPush ? (
                        <span
                          title={t('mcp.missingSecretsGateTip', { keys: missingKeysStr })}
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium"
                          style={{ background: 'rgba(251,191,36,0.16)', color: 'var(--color-warning)', border: '1px solid rgba(251,191,36,0.35)' }}
                        >
                          <AlertTriangle size={11} />
                          {t('mcp.missingSecretsBadge', { count: srv.missingSecrets?.length ?? 1 })}
                        </span>
                      ) : hasAnySecrets ? (
                        <span
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px]"
                          style={{ background: 'rgba(52,211,153,0.12)', color: 'var(--color-success)' }}
                        >
                          <Lock size={10} />
                          {t('mcp.readyBadge')}
                        </span>
                      ) : null}
                    </div>

                    {batchMode ? (
                      <div
                        title={!srv.readyToPush ? t('mcp.missingSecretsGateTip', { keys: missingKeysStr }) : undefined}
                        className={`w-5 h-5 rounded-md flex items-center justify-center border ${!srv.readyToPush ? 'opacity-35 cursor-not-allowed' : ''}`}
                        style={selected ? {
                          background: 'var(--accent-primary)',
                          borderColor: 'var(--accent-primary)',
                          color: '#fff',
                        } : {
                          borderColor: 'var(--border-base)',
                          background: 'var(--bg-elevated)',
                        }}
                      >
                        {selected && <Check size={12} />}
                      </div>
                    ) : (
                      <div className="flex items-center gap-1">
                        {(srv.pushedAgents ?? []).length > 0 ? (
                          (srv.pushedAgents ?? []).map(agent => {
                            const remote = isRemoteTargetKey(agent)
                            return (
                              <span key={agent} title={formatTargetDisplay(agent)} className="relative inline-flex shrink-0">
                                <ToolIcon name={agent} size={18} />
                                {remote && (
                                  <span
                                    className="absolute -bottom-0.5 -right-0.5 w-2 h-2 rounded-full ring-1 ring-[var(--bg-surface)]"
                                    style={{ background: 'var(--accent-primary)' }}
                                  />
                                )}
                              </span>
                            )
                          })
                        ) : (
                          <span className="text-[11px]" style={{ color: 'var(--text-disabled)' }}>
                            {t('mcp.notDistributed')}
                          </span>
                        )}
                      </div>
                    )}
                  </div>

                  {/* Name & Description */}
                  <div>
                    <h3 className="text-sm font-semibold truncate" style={{ color: 'var(--text-primary)' }}>
                      {srv.name}
                    </h3>
                    {srv.description && (
                      <p className="text-xs mt-0.5 line-clamp-1" style={{ color: 'var(--text-muted)' }}>
                        {srv.description}
                      </p>
                    )}
                  </div>

                  {/* Command / URL summary */}
                  <div
                    className="rounded-lg px-2.5 py-1.5 font-mono text-xs truncate"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)', color: 'var(--text-secondary)' }}
                    title={endpointSummary}
                  >
                    {endpointSummary}
                  </div>

                  {/* Env / Header Key Chips */}
                  {keyChips.length > 0 && (
                    <div className="flex flex-wrap gap-1">
                      {keyChips.map(chip => (
                        <span
                          key={chip.key}
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono"
                          style={chip.secret && !chip.configured ? {
                            background: 'rgba(251,191,36,0.14)',
                            color: 'var(--color-warning)',
                            border: '1px solid rgba(251,191,36,0.35)',
                          } : {
                            background: 'var(--bg-elevated)',
                            color: 'var(--text-muted)',
                            border: '1px solid var(--border-base)',
                          }}
                        >
                          {chip.secret && <Lock size={10} />}
                          {chip.key}
                        </span>
                      ))}
                    </div>
                  )}

                  {/* Footer Actions */}
                  {!batchMode && (
                    <div
                      className="mt-auto pt-2 flex items-center justify-between gap-2"
                      style={{ borderTop: '1px solid var(--border-base)' }}
                      onClick={e => e.stopPropagation()}
                    >
                      {!srv.readyToPush ? (
                        <GlassButton
                          size="md"
                          material="tinted"
                          className="bg-[rgba(251,191,36,0.16)] text-[var(--color-warning)]"
                          icon={<KeyRound />}
                          iconPosition="start"
                          onClick={() => void openEditDrawer(srv.name)}
                        >
                          {t('mcp.configureSecretsNow')}
                        </GlassButton>
                      ) : (
                        <GlassButton
                          size="md"
                          material="tinted"
                          className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                          icon={<Share2 />}
                          iconPosition="start"
                          onClick={() => openDistributeDialog(srv)}
                        >
                          {t('mcp.manageDistribute')}
                        </GlassButton>
                      )}

                      <GlassButtonGroup
                        aria-label={srv.name}
                        size="md"
                        material="tinted"
                        className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                      >
                        {!srv.readyToPush && (srv.pushedAgents ?? []).length > 0 && (
                          <GlassButtonGroupItem
                            aria-label={t('mcp.manageDistribute')}
                            title={t('mcp.manageDistribute')}
                            className="px-0"
                            onClick={() => openDistributeDialog(srv)}
                          >
                            <Share2 />
                          </GlassButtonGroupItem>
                        )}
                        <GlassButtonGroupItem
                          aria-label={srv.enabled ? t('mcp.disableServer') : t('mcp.enableServer')}
                          title={srv.enabled ? t('mcp.disableServer') : t('mcp.enableServer')}
                          className={`px-0 ${srv.enabled ? 'text-[var(--color-success)]' : 'text-[var(--text-muted)]'}`}
                          onClick={() => void handleToggleEnabled(srv)}
                        >
                          <Power />
                        </GlassButtonGroupItem>
                        <GlassButtonGroupItem
                          aria-label={t('common.delete')}
                          title={t('common.delete')}
                          className="px-0 text-[var(--color-error)]"
                          onClick={() => {
                            setDeleteTarget(srv)
                            setDeleteAlsoAgents(true)
                          }}
                        >
                          <Trash2 />
                        </GlassButtonGroupItem>
                      </GlassButtonGroup>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* Server Editor Dialog */}
      <GlassDialog
        open={drawerOpen}
        dismissible={!drawerSaving}
        onOpenChange={(next, details) => {
          if (next) return
          // The pane is fully controlled by the parent: Save keeps it open until the
          // save finishes (success closes it, failure shows the error below).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!drawerSaving) setDrawerOpen(false)
        }}
      >
        <GlassDialogContent className="w-[min(42rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Plug style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>
            {draft.originalName ? t('mcp.editServer') : t('mcp.createServer')}
          </GlassDialogTitle>

          <div className="min-h-0 flex-1 overflow-y-auto pr-1 space-y-5">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <Field name="mcp-name">
                <FieldLabel className="mb-1.5 block text-xs opacity-60">{t('mcp.fieldName')}</FieldLabel>
                <GlassInput
                  size="lg"
                  value={draft.name}
                  onValueChange={value => setDraft(prev => ({ ...prev, name: value }))}
                  placeholder={t('mcp.fieldNamePlaceholder')}
                  clearLabel={t('common.clear')}
                  className="w-full"
                  inputClassName="font-mono"
                />
              </Field>
              <Field name="mcp-description">
                <FieldLabel className="mb-1.5 block text-xs opacity-60">{t('mcp.fieldDesc')}</FieldLabel>
                <GlassInput
                  size="lg"
                  value={draft.description}
                  onValueChange={value => setDraft(prev => ({ ...prev, description: value }))}
                  placeholder={t('mcp.fieldDescPlaceholder')}
                  clearLabel={t('common.clear')}
                  className="w-full"
                />
              </Field>
            </div>

            <div>
              <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                {t('mcp.fieldTransport')}
              </label>
              <GlassTabs
                aria-label={t('mcp.fieldTransport')}
                size="md"
                value={draft.transport}
                onValueChange={value => setDraft(prev => ({ ...prev, transport: value as 'stdio' | 'http' | 'sse' }))}
                highlightClassName="bg-[var(--bg-elevated)]"
                options={[
                  { value: 'stdio', label: t('mcp.transportStdio') },
                  { value: 'http', label: t('mcp.transportHttp') },
                  { value: 'sse', label: t('mcp.transportSse') },
                ]}
              />
            </div>

            {draft.transport === 'stdio' ? (
              <>
                <Field name="mcp-command">
                  <FieldLabel className="mb-1.5 block text-xs opacity-60">{t('mcp.fieldCommand')}</FieldLabel>
                  <GlassInput
                    size="lg"
                    value={draft.command}
                    onValueChange={value => setDraft(prev => ({ ...prev, command: value }))}
                    placeholder={t('mcp.fieldCommandPlaceholder')}
                    clearLabel={t('common.clear')}
                    className="w-full"
                    inputClassName="font-mono"
                  />
                </Field>
                <div>
                  <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                    {t('mcp.fieldArgs')}
                  </label>
                  <textarea
                    rows={3}
                    value={draft.argsText}
                    onChange={e => setDraft(prev => ({ ...prev, argsText: e.target.value }))}
                    placeholder={t('mcp.fieldArgsPlaceholder')}
                    className="input-base font-mono text-xs"
                  />
                </div>
                <KeyValueEditorSection
                  title={t('mcp.fieldEnv')}
                  rows={draft.envRows}
                  onChange={rows => setDraft(prev => ({ ...prev, envRows: rows }))}
                  t={t}
                />
              </>
            ) : (
              <>
                <Field name="mcp-url">
                  <FieldLabel className="mb-1.5 block text-xs opacity-60">{t('mcp.fieldUrl')}</FieldLabel>
                  <GlassInput
                    size="lg"
                    value={draft.url}
                    onValueChange={value => setDraft(prev => ({ ...prev, url: value }))}
                    placeholder={t('mcp.fieldUrlPlaceholder')}
                    clearLabel={t('common.clear')}
                    className="w-full"
                    inputClassName="font-mono"
                  />
                </Field>
                <KeyValueEditorSection
                  title={t('mcp.fieldHeaders')}
                  rows={draft.headerRows}
                  onChange={rows => setDraft(prev => ({ ...prev, headerRows: rows }))}
                  t={t}
                />
              </>
            )}

            <div
              className="rounded-xl p-3 flex items-start gap-2.5 text-xs"
              style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-muted)' }}
            >
              <Lock size={14} className="mt-0.5 shrink-0" style={{ color: 'var(--accent-primary)' }} />
              <span>{t('mcp.secretNotice')}</span>
            </div>
          </div>

          {drawerError && (
            <div
              className="rounded-xl px-3 py-2 text-xs break-all"
              style={{ background: 'rgba(248,113,113,0.12)', border: '1px solid rgba(248,113,113,0.35)', color: 'var(--color-error)' }}
            >
              {drawerError}
            </div>
          )}

          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setDrawerOpen(false)} disabled={drawerSaving}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              onClick={() => void handleSaveDraft()}
              disabled={drawerSaving || !draft.name.trim()}
            >
              {drawerSaving ? t('common.saving') : t('common.save')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Single-Card Distribution Dialog */}
      <GlassDialog
        open={Boolean(distTargetServer)}
        dismissible={!distSaving}
        onOpenChange={(next, details) => {
          if (next) return
          // Fully controlled by the parent: Confirm keeps the pane open until the
          // distribution finishes (success closes it, conflicts/errors keep it up).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!distSaving) setDistTargetServer(null)
        }}
      >
        <GlassDialogContent className="w-[min(30rem,calc(100%-2rem))]">
          {distTargetServer && (
            <>
              <GlassDialogIcon>
                <Share2 style={{ color: 'var(--accent-primary)' }} />
              </GlassDialogIcon>
              <GlassDialogTitle>
                {t('mcp.distributeTitle', { name: distTargetServer.name })}
              </GlassDialogTitle>
              <GlassDialogDescription>{t('mcp.distributeHint')}</GlassDialogDescription>

              {!distTargetServer.readyToPush && (
                <div
                  className="rounded-xl p-3 flex items-center justify-between gap-2 text-xs"
                  style={{ background: 'rgba(251,191,36,0.14)', border: '1px solid rgba(251,191,36,0.35)', color: 'var(--color-warning)' }}
                >
                  <span>
                    {t('mcp.missingSecretsGateTip', { keys: formatMCPMissingSecretKeys(distTargetServer.missingSecrets) })}
                  </span>
                  <GlassButton
                    size="md"
                    material="tinted"
                    className="shrink-0 bg-[rgba(251,191,36,0.22)] text-[var(--color-warning)]"
                    onClick={() => {
                      const name = distTargetServer.name
                      setDistTargetServer(null)
                      void openEditDrawer(name)
                    }}
                  >
                    {t('mcp.configureSecretsNow')}
                  </GlassButton>
                </div>
              )}

              <div className="min-h-0 space-y-3 max-h-72 overflow-y-auto">
                {groupedTargets.map(group => (
                  <div key={group.hostId} className="space-y-1.5">
                    {showTargetHostHeaders && (
                      <div className="flex items-center gap-1.5 text-[11px] font-medium px-1" style={{ color: 'var(--text-muted)' }}>
                        <span>{group.hostName}</span>
                        {!group.isLocal && (
                          <span
                            className="inline-block w-1.5 h-1.5 rounded-full"
                            style={{ background: group.hostState === 'connected' ? 'var(--color-success)' : 'var(--text-muted)' }}
                          />
                        )}
                      </div>
                    )}
                    {group.items.map(target => {
                      const checked = distSelectedAgents.includes(target.agentName)
                      const disableAdd = !checked && !distTargetServer.readyToPush
                      const label = target.displayName || parseTargetKey(target.agentName).agentName
                      return (
                        <div
                          key={target.agentName}
                          className={`flex items-center gap-3 p-2.5 rounded-xl border transition-all ${disableAdd ? 'opacity-45 cursor-not-allowed' : ''}`}
                          style={checked ? {
                            background: 'var(--accent-glow)',
                            borderColor: 'var(--border-accent)',
                          } : {
                            background: 'var(--bg-surface)',
                            borderColor: 'var(--border-base)',
                          }}
                        >
                          <ToolIcon name={target.agentKind || target.agentName} size={22} />
                          <div className="min-w-0 flex-1">
                            <Checkbox
                              checked={checked}
                              disabled={disableAdd}
                              onChange={() =>
                                setDistSelectedAgents(prev =>
                                  checked ? prev.filter(n => n !== target.agentName) : [...prev, target.agentName],
                                )
                              }
                              label={label}
                              description={target.mcpConfigPath}
                            />
                          </div>
                        </div>
                      )
                    })}
                  </div>
                ))}
              </div>

              {distError && (
                <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
                  {distError}
                </div>
              )}

              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDistTargetServer(null)}>
                  {t('common.cancel')}
                </GlassDialogClose>
                <GlassDialogClose
                  variant="solid"
                  disabled={distSaving || (distSelectedAgents.length > 0 && !distTargetServer.readyToPush)}
                  onClick={() => void submitSingleDistribution(distTargetServer.name, distSelectedAgents, false)}
                >
                  {distSaving ? t('common.saving') : t('common.confirm')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Paste JSON Import Dialog */}
      <GlassDialog
        open={pasteOpen}
        dismissible={!pasteBusy}
        onOpenChange={(next, details) => {
          if (next) return
          // Fully controlled by the parent: Import keeps the pane open until the
          // import finishes (success closes it, failure shows the error below).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!pasteBusy) setPasteOpen(false)
        }}
      >
        <GlassDialogContent className="w-[min(42.5rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <FileCode2 style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('mcp.pasteTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('mcp.pasteHint')}</GlassDialogDescription>

          <div className="min-h-0 flex-1 overflow-y-auto pr-1 space-y-4">
            <textarea
              rows={7}
              value={rawSnippet}
              onChange={e => setRawSnippet(e.target.value)}
              placeholder={t('mcp.pastePlaceholder')}
              className="input-base font-mono text-xs"
            />

            <div className="flex items-center justify-between gap-2">
              <Checkbox
                size="sm"
                label={t('mcp.overwriteExisting')}
                checked={pasteOverwrite}
                onChange={next => {
                  setPasteOverwrite(next)
                  if (next) {
                    setParsedItems(prev => prev.map(p => ({ ...p, selected: true })))
                  }
                }}
              />
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                onClick={() => void handleParseSnippet()}
                disabled={pasteBusy || !rawSnippet.trim()}
              >
                {t('mcp.parseAction')}
              </GlassButton>
            </div>

            {parsedItems.length > 0 && (
              <div className="space-y-3 max-h-64 overflow-y-auto pr-1">
                {parsedItems.map((item, idx) => (
                  <div
                    key={`${item.name}-${idx}`}
                    className="rounded-xl p-3 space-y-2"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                  >
                    <div className="flex items-center gap-2.5">
                      <Checkbox
                        size="sm"
                        label=""
                        checked={item.selected}
                        onChange={checked =>
                          setParsedItems(prev =>
                            prev.map((p, i) => (i === idx ? { ...p, selected: checked } : p)),
                          )
                        }
                      />
                      <input
                        value={item.name}
                        onChange={e =>
                          setParsedItems(prev =>
                            prev.map((p, i) => (i === idx ? { ...p, name: e.target.value } : p)),
                          )
                        }
                        className="input-base font-mono text-xs py-1 max-w-[200px]"
                      />
                      <span className="text-[10px] font-mono uppercase px-2 py-0.5 rounded" style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}>
                        {item.transport}
                      </span>
                      {item.existingInLibrary && (
                        <span className="text-[11px] px-2 py-0.5 rounded" style={{ background: 'rgba(251,191,36,0.14)', color: 'var(--color-warning)' }}>
                          {t('mcp.existsTag')}
                        </span>
                      )}
                    </div>
                    <p className="text-xs font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                      {item.transport === 'stdio' ? [item.command, ...item.args].join(' ') : item.url}
                    </p>
                    {(item.envRows.length > 0 || item.headerRows.length > 0) && (
                      <div className="space-y-1.5 pt-1">
                        {(item.transport === 'stdio' ? item.envRows : item.headerRows).map((row, rIdx) => (
                          <div key={`${row.key}-${rIdx}`} className="flex items-center gap-2">
                            <span className="font-mono text-xs w-44 truncate" style={{ color: 'var(--text-secondary)' }} title={row.key}>
                              {row.key}
                            </span>
                            <input
                              type={row.secret ? 'password' : 'text'}
                              value={row.value}
                              placeholder={row.secret ? t('mcp.secretValuePlaceholder') : t('mcp.valuePlaceholder')}
                              onChange={e =>
                                setParsedItems(prev =>
                                  prev.map((p, i) => {
                                    if (i !== idx) return p
                                    const keyField = p.transport === 'stdio' ? 'envRows' : 'headerRows'
                                    return {
                                      ...p,
                                      [keyField]: p[keyField].map((r, j) => (j === rIdx ? { ...r, value: e.target.value } : r)),
                                    }
                                  }),
                                )
                              }
                              className="input-base flex-1 font-mono text-xs py-1"
                            />
                            <button
                              type="button"
                              onClick={() =>
                                setParsedItems(prev =>
                                  prev.map((p, i) => {
                                    if (i !== idx) return p
                                    const keyField = p.transport === 'stdio' ? 'envRows' : 'headerRows'
                                    return {
                                      ...p,
                                      [keyField]: p[keyField].map((r, j) => (j === rIdx ? { ...r, secret: !r.secret } : r)),
                                    }
                                  }),
                                )
                              }
                              className="px-2 py-1 rounded text-[11px] flex items-center gap-1 shrink-0"
                              style={row.secret ? {
                                background: 'rgba(251,191,36,0.16)',
                                color: 'var(--color-warning)',
                              } : {
                                background: 'var(--bg-elevated)',
                                color: 'var(--text-muted)',
                              }}
                              title={row.secret ? t('mcp.secretToggleOn') : t('mcp.secretToggleOff')}
                            >
                              {row.secret ? <Lock size={11} /> : <Unlock size={11} />}
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

          </div>

          {pasteError && (
            <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
              {pasteError}
            </div>
          )}

          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setPasteOpen(false)}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              disabled={pasteBusy || parsedItems.filter(p => p.selected).length === 0}
              onClick={() => void handleImportParsed()}
            >
              {t('mcp.importSelected', { count: parsedItems.filter(p => p.selected).length })}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Scan Local Agents Import Dialog */}
      <GlassDialog
        open={scanOpen}
        dismissible={!scanBusy}
        onOpenChange={(next, details) => {
          if (next) return
          // Fully controlled by the parent: Import keeps the pane open until the
          // import finishes (success closes it, failure shows the error below).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!scanBusy) setScanOpen(false)
        }}
      >
        <GlassDialogContent className="w-[min(42.5rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Download style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('mcp.scanTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('mcp.scanHint')}</GlassDialogDescription>

          <div className="min-h-0 flex-1 overflow-y-auto pr-1 space-y-4">
            {scanBusy && scannedItems.length === 0 ? (
              <div className="py-8 text-center text-sm" style={{ color: 'var(--text-muted)' }}>
                {t('common.loading')}
              </div>
            ) : scannedItems.length === 0 ? (
              <div className="py-6 text-center text-xs rounded-xl" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
                {t('mcp.scanEmpty')}
              </div>
            ) : (
              <div className="space-y-2.5 max-h-72 overflow-y-auto pr-1">
                {scannedItems.map((item, idx) => {
                  const keys = item.transport === 'stdio' ? item.envKeys : item.headerKeys
                  return (
                    <div
                      key={item.id}
                      className="rounded-xl p-3 space-y-2"
                      style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                    >
                      <div className="flex items-center gap-2.5 flex-wrap">
                        <Checkbox
                          size="sm"
                          label=""
                          checked={item.selected}
                          onChange={checked =>
                            setScannedItems(prev =>
                              prev.map((s, i) => (i === idx ? { ...s, selected: checked } : s)),
                            )
                          }
                        />
                        <ToolIcon name={item.agentName} size={18} />
                        <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{formatTargetDisplay(item.agentName)}</span>
                        <span className="font-mono text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>{item.name}</span>
                        <span className="text-[10px] font-mono uppercase px-2 py-0.5 rounded" style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}>
                          {item.transport}
                        </span>
                        {item.existingInLibrary && (
                          <span className="text-[11px] px-2 py-0.5 rounded" style={{ background: 'rgba(251,191,36,0.14)', color: 'var(--color-warning)' }}>
                            {t('mcp.existsTag')}
                          </span>
                        )}
                      </div>
                      <p className="text-xs font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                        {item.transport === 'stdio' ? [item.command, ...(item.args ?? [])].join(' ') : item.url}
                      </p>
                      {keys.length > 0 && (
                        <div className="flex flex-wrap gap-1.5">
                          {keys.map((k, kIdx) => (
                            <button
                              key={k.key}
                              type="button"
                              onClick={() =>
                                setScannedItems(prev =>
                                  prev.map((s, i) => {
                                    if (i !== idx) return s
                                    const field = s.transport === 'stdio' ? 'envKeys' : 'headerKeys'
                                    return {
                                      ...s,
                                      [field]: s[field].map((entry, j) =>
                                        j === kIdx ? { ...entry, secret: !entry.secret } : entry,
                                      ),
                                    }
                                  }),
                                )
                              }
                              className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono"
                              style={k.secret ? {
                                background: 'rgba(52,211,153,0.14)',
                                color: 'var(--color-success)',
                                border: '1px solid rgba(52,211,153,0.35)',
                              } : {
                                background: 'var(--bg-elevated)',
                                color: 'var(--text-muted)',
                                border: '1px solid var(--border-base)',
                              }}
                              title={k.secret ? t('mcp.secretToggleOn') : t('mcp.secretToggleOff')}
                            >
                              {k.secret ? <Lock size={10} /> : <Unlock size={10} />}
                              {k.key}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  )
                })}
              </div>
            )}

          </div>

          <div className="space-y-1.5">
            <Checkbox
              size="sm"
              label={t('mcp.adoptManaged')}
              checked={scanAdoptManaged}
              onChange={setScanAdoptManaged}
            />
            <Checkbox
              size="sm"
              label={t('mcp.overwriteExisting')}
              checked={scanOverwrite}
              onChange={setScanOverwrite}
            />
          </div>

          {scanError && (
            <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
              {scanError}
            </div>
          )}

          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setScanOpen(false)}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              disabled={scanBusy || scannedItems.filter(s => s.selected).length === 0}
              onClick={() => void handleImportScanned()}
            >
              {t('mcp.importSelected', { count: scannedItems.filter(s => s.selected).length })}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Conflict Confirmation Dialog */}
      <GlassDialog
        open={Boolean(pendingConflicts)}
        onOpenChange={(next, details) => {
          if (next) return
          // The answers run async work that clears pendingConflicts itself when it
          // finishes; keep the pane up while it runs (and on failure).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setPendingConflicts(null)
        }}
      >
        <GlassDialogContent className="w-[min(28.75rem,calc(100%-2rem))]">
          {pendingConflicts && (
            <>
              <GlassDialogIcon>
                <AlertTriangle style={{ color: 'var(--color-warning)' }} />
              </GlassDialogIcon>
              <GlassDialogTitle>{t('mcp.conflictTitle')}</GlassDialogTitle>
              <GlassDialogDescription>{t('mcp.conflictDesc')}</GlassDialogDescription>
              <div
                className="min-h-0 rounded-xl p-3 space-y-1.5 max-h-44 overflow-y-auto"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                {pendingConflicts.conflicts.map((c, idx) => (
                  <div key={`${c.agentName}-${c.serverName}-${idx}`} className="flex items-center gap-2 text-xs">
                    <ToolIcon name={c.agentName} size={16} />
                    <span style={{ color: 'var(--text-secondary)' }}>{formatTargetDisplay(c.agentName)}</span>
                    <span style={{ color: 'var(--text-muted)' }}>→</span>
                    <span className="font-mono font-semibold" style={{ color: 'var(--text-primary)' }}>{c.serverName}</span>
                  </div>
                ))}
              </div>
              <GlassDialogFooter>
                {pendingConflicts.kind === 'batch' ? (
                  <>
                    <GlassDialogClose onClick={() => void executeBatchPush(false)}>
                      {t('mcp.conflictSkip')}
                    </GlassDialogClose>
                    <GlassDialogClose variant="solid" onClick={() => void executeBatchPush(true)}>
                      {t('mcp.conflictOverwrite')}
                    </GlassDialogClose>
                  </>
                ) : (
                  <>
                    <GlassDialogClose onClick={() => setPendingConflicts(null)}>
                      {t('common.cancel')}
                    </GlassDialogClose>
                    <GlassDialogClose
                      variant="solid"
                      onClick={() =>
                        void submitSingleDistribution(
                          pendingConflicts.serverName!,
                          pendingConflicts.agentNames ?? [],
                          true,
                        )
                      }
                    >
                      {t('mcp.conflictOverwrite')}
                    </GlassDialogClose>
                  </>
                )}
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete Server Dialog */}
      <GlassDialog
        open={Boolean(deleteTarget)}
        dismissible={!deleting}
        onOpenChange={(next, details) => {
          if (next) return
          // Fully controlled by the parent: Delete keeps the pane open until the
          // deletion finishes (success closes it, failure keeps it up).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!deleting) setDeleteTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(27.5rem,calc(100%-2rem))]">
          {deleteTarget && (
            <>
              <GlassDialogTitle>
                {t('mcp.deleteServerTitle', { name: deleteTarget.name })}
              </GlassDialogTitle>
              <GlassDialogDescription>{t('mcp.deleteServerDesc')}</GlassDialogDescription>
              <Checkbox
                size="sm"
                label={t('mcp.deleteAlsoRemoveAgents')}
                checked={deleteAlsoAgents}
                onChange={setDeleteAlsoAgents}
              />
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDeleteTarget(null)}>
                  {t('common.cancel')}
                </GlassDialogClose>
                <GlassDialogClose
                  variant="solid"
                  disabled={deleting}
                  onClick={() => void confirmDelete()}
                >
                  {t('common.delete')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

function KeyValueEditorSection({
  title,
  rows,
  onChange,
  t,
}: {
  title: string
  rows: KeyValueRow[]
  onChange: (rows: KeyValueRow[]) => void
  t: (key: any, vars?: any) => string
}) {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <label className="text-xs" style={{ color: 'var(--text-muted)' }}>{title}</label>
        <GlassButton
          size="md"
          material="tinted"
          className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
          icon={<Plus />}
          iconPosition="start"
          onClick={() => onChange([...rows, { key: '', value: '', secret: false, revealed: false }])}
        >
          {t('mcp.addKvRow')}
        </GlassButton>
      </div>
      {rows.map((row, idx) => (
        <div key={idx} className="flex items-center gap-2">
          <input
            value={row.key}
            onChange={e => {
              const nextKey = e.target.value
              const autoSecret = !row.key && isLikelySecretKeyName(nextKey) ? true : row.secret
              onChange(rows.map((r, i) => (i === idx ? { ...r, key: nextKey, secret: autoSecret } : r)))
            }}
            placeholder={t('mcp.keyPlaceholder')}
            className="input-base font-mono text-xs w-48"
          />
          <div className="relative flex-1 flex items-center">
            <input
              type={row.secret && !row.revealed ? 'password' : 'text'}
              value={row.value}
              onChange={e =>
                onChange(rows.map((r, i) => (i === idx ? { ...r, value: e.target.value } : r)))
              }
              placeholder={row.secret ? t('mcp.secretValuePlaceholder') : t('mcp.valuePlaceholder')}
              className="input-base font-mono text-xs w-full pr-8"
            />
            {row.secret && (
              <button
                type="button"
                onClick={() =>
                  onChange(rows.map((r, i) => (i === idx ? { ...r, revealed: !r.revealed } : r)))
                }
                className="absolute right-2 p-1"
                style={{ color: 'var(--text-muted)' }}
              >
                {row.revealed ? <EyeOff size={13} /> : <Eye size={13} />}
              </button>
            )}
          </div>
          <button
            type="button"
            onClick={() =>
              onChange(rows.map((r, i) => (i === idx ? { ...r, secret: !r.secret } : r)))
            }
            className="px-2.5 py-1.5 rounded-lg text-xs flex items-center gap-1 shrink-0 transition-colors"
            style={row.secret ? {
              background: 'rgba(251,191,36,0.16)',
              color: 'var(--color-warning)',
              border: '1px solid rgba(251,191,36,0.35)',
            } : {
              background: 'var(--bg-elevated)',
              color: 'var(--text-muted)',
              border: '1px solid var(--border-base)',
            }}
            title={row.secret ? t('mcp.secretToggleOn') : t('mcp.secretToggleOff')}
          >
            {row.secret ? <Lock size={12} /> : <Unlock size={12} />}
          </button>
          <button
            type="button"
            onClick={() => onChange(rows.filter((_, i) => i !== idx))}
            className="p-1.5 rounded-lg"
            style={{ color: 'var(--text-muted)' }}
          >
            <Trash2 size={13} />
          </button>
        </div>
      ))}
    </div>
  )
}

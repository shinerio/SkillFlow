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
  X,
} from 'lucide-react'
import SkillListControls from '../components/SkillListControls'
import AnimatedDialog from '../components/ui/AnimatedDialog'
import { ToolIcon } from '../config/toolIcons'
import { useLanguage } from '../contexts/LanguageContext'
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

export default function MCP() {
  const { t } = useLanguage()
  const [servers, setServers] = useState<MCPServerCardItem[]>([])
  const [targets, setTargets] = useState<TargetStatusItem[]>([])
  const [loading, setLoading] = useState(true)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [banner, setBanner] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)

  // Batch push inline mode
  const [batchMode, setBatchMode] = useState(false)
  const [selectedServers, setSelectedServers] = useState<string[]>([])
  const [selectedAgents, setSelectedAgents] = useState<string[]>([])
  const [batchPushMode, setBatchPushMode] = useState<'merge' | 'takeover'>('merge')
  const [pushing, setPushing] = useState(false)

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
    setBanner({ tone, text })
  }, [])

  const reloadAll = useCallback(async () => {
    setLoading(true)
    try {
      const [srvList, targetList] = await Promise.all([
        ListMCPServers(),
        ListMCPPushTargets(),
      ])
      setServers((srvList ?? []) as MCPServerCardItem[])
      setTargets((targetList ?? []) as TargetStatusItem[])
    } catch (err: any) {
      showBanner('error', String(err?.message ?? err))
    } finally {
      setLoading(false)
    }
  }, [showBanner])

  useEffect(() => {
    void reloadAll()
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

  // ── Batch Push ─────────────────────────────────────────────────────────────

  const enterBatchMode = () => {
    setBatchMode(true)
    setSelectedServers(selectAllReadyVisibleServers(visibleServers.filter(s => s.enabled)))
    setSelectedAgents(targets.map(item => item.agentName))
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
        showBanner('error', failed.map((f: any) => `${f.agentName}: ${f.error}`).join('; '))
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
        setDistError(failed.map((f: any) => `${f.agentName}: ${f.error}`).join('; '))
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
            revealed: false,
          })),
          headerRows: (item.detail.headerEntries ?? []).map((e: any) => ({
            key: e.key,
            value: e.value ?? '',
            secret: Boolean(e.secret),
            revealed: false,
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

  const renderSyncStatusBadge = (status: string) => {
    switch (status) {
      case 'synced':
        return (
          <span className="text-[11px] px-2 py-0.5 rounded-full" style={{ background: 'rgba(52,211,153,0.14)', color: 'var(--color-success)' }}>
            ✓ {t('mcp.statusSynced')}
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
                <button
                  type="button"
                  onClick={() =>
                    setSelectedServers(allReadySelected ? [] : allReadyVisibleNames)
                  }
                  disabled={allReadyVisibleNames.length === 0}
                  className="btn-secondary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm disabled:opacity-40"
                >
                  <CheckSquare size={14} />
                  {allReadySelected ? t('mcp.deselectAll') : t('mcp.selectAllReady')}
                </button>
                <button
                  type="button"
                  onClick={() => void handleStartBatchPush()}
                  disabled={!batchCanPush || pushing}
                  className="btn-primary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm disabled:opacity-50"
                >
                  {pushing ? <RefreshCw size={14} className="animate-spin" /> : <ArrowUpFromLine size={14} />}
                  {t('mcp.startPush', { count: selectedServers.length })}
                </button>
                <button
                  type="button"
                  onClick={exitBatchMode}
                  className="px-3 py-1.5 rounded-lg text-sm"
                  style={{ color: 'var(--text-muted)' }}
                >
                  {t('common.cancel')}
                </button>
              </>
            ) : (
              <>
                <button
                  type="button"
                  onClick={openPasteDialog}
                  className="btn-secondary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm"
                >
                  <FileCode2 size={14} />
                  {t('mcp.pasteJson')}
                </button>
                <button
                  type="button"
                  onClick={() => void openScanDialog()}
                  className="btn-secondary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm"
                >
                  <Download size={14} />
                  {t('mcp.importFromAgent')}
                </button>
                <button
                  type="button"
                  onClick={enterBatchMode}
                  disabled={servers.length === 0 || targets.length === 0}
                  className="btn-secondary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm disabled:opacity-40"
                >
                  <ArrowUpFromLine size={14} />
                  {t('mcp.batchPush')}
                </button>
                <button
                  type="button"
                  onClick={openCreateDrawer}
                  className="btn-primary flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm"
                >
                  <Plus size={14} />
                  {t('mcp.newServer')}
                </button>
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
        <div
          className="rounded-xl p-3 space-y-2"
          style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}
        >
          {batchMode ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <span className="text-xs font-medium" style={{ color: 'var(--text-primary)' }}>
                    {t('mcp.batchTargetsTitle')}
                  </span>
                  <span className="ml-2 text-xs" style={{ color: 'var(--text-muted)' }}>
                    {t('mcp.batchHint', { servers: selectedServers.length, agents: selectedAgents.length })}
                  </span>
                </div>
                <div className="flex items-center gap-1.5 text-xs">
                  <span style={{ color: 'var(--text-muted)' }}>{t('mcp.pushModeLabel')}:</span>
                  {(['merge', 'takeover'] as const).map(m => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setBatchPushMode(m)}
                      className="px-2.5 py-1 rounded-lg transition-all"
                      style={batchPushMode === m ? {
                        background: 'var(--active-surface)',
                        color: 'var(--active-text)',
                        border: '1px solid var(--active-border)',
                      } : {
                        background: 'var(--bg-surface)',
                        color: 'var(--text-muted)',
                        border: '1px solid var(--border-base)',
                      }}
                    >
                      {m === 'merge' ? t('mcp.pushModeMerge') : t('mcp.pushModeTakeover')}
                    </button>
                  ))}
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                {targets.map(target => {
                  const checked = selectedAgents.includes(target.agentName)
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
                        background: 'var(--bg-surface)',
                        color: 'var(--text-secondary)',
                        border: '1px solid var(--border-base)',
                      }}
                    >
                      <ToolIcon name={target.agentName} size={18} />
                      <span>{target.agentName}</span>
                      {checked && <Check size={12} />}
                    </button>
                  )
                })}
              </div>
            </>
          ) : (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-medium" style={{ color: 'var(--text-primary)' }}>
                  {t('mcp.autoSyncTitle')}
                </span>
                <span className="text-xs" style={{ color: 'var(--text-muted)' }}>
                  {t('mcp.autoSyncHint')}
                </span>
              </div>
              {targets.length === 0 ? (
                <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('mcp.noTargets')}</p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {targets.map(target => {
                    const currentChoice: 'off' | 'merge' | 'takeover' = !target.autoPush
                      ? 'off'
                      : target.mode === 'takeover'
                        ? 'takeover'
                        : 'merge'
                    return (
                      <div
                        key={target.agentName}
                        className="flex items-center gap-2 px-2.5 py-1.5 rounded-xl"
                        style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                      >
                        <ToolIcon name={target.agentName} size={18} />
                        <span className="text-xs font-medium" style={{ color: 'var(--text-primary)' }}>
                          {target.agentName}
                        </span>
                        {renderSyncStatusBadge(target.status)}
                        <div className="flex items-center rounded-lg p-0.5" style={{ background: 'var(--bg-elevated)' }}>
                          {([
                            ['off', t('mcp.modeOff')],
                            ['merge', t('mcp.modeMerge')],
                            ['takeover', t('mcp.modeTakeover')],
                          ] as const).map(([val, label]) => (
                            <button
                              key={val}
                              type="button"
                              onClick={() => void handleAutoSyncChange(target.agentName, val)}
                              className="px-2 py-0.5 rounded-md text-[11px] transition-colors"
                              style={currentChoice === val ? {
                                background: val === 'off' ? 'var(--bg-overlay)' : 'var(--active-surface)',
                                color: val === 'off' ? 'var(--text-primary)' : 'var(--active-text)',
                              } : {
                                color: 'var(--text-muted)',
                              }}
                            >
                              {label}
                            </button>
                          ))}
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </>
          )}
        </div>

        {banner && (
          <div
            className="flex items-center justify-between rounded-xl px-3 py-2 text-xs"
            style={banner.tone === 'success' ? {
              background: 'rgba(52,211,153,0.12)',
              border: '1px solid rgba(52,211,153,0.35)',
              color: 'var(--color-success)',
            } : {
              background: 'rgba(248,113,113,0.12)',
              border: '1px solid rgba(248,113,113,0.35)',
              color: 'var(--color-error)',
            }}
          >
            <span className="break-all">{banner.text}</span>
            <button type="button" onClick={() => setBanner(null)} className="ml-2 opacity-70 hover:opacity-100">
              <X size={13} />
            </button>
          </div>
        )}
      </div>

      {/* Main Grid */}
      <div className="flex-1 overflow-y-auto p-6">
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
                          (srv.pushedAgents ?? []).map(agent => (
                            <span key={agent} title={agent}>
                              <ToolIcon name={agent} size={18} />
                            </span>
                          ))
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
                        <button
                          type="button"
                          onClick={() => void openEditDrawer(srv.name)}
                          className="flex items-center gap-1 text-xs font-medium px-2.5 py-1 rounded-lg"
                          style={{ background: 'rgba(251,191,36,0.16)', color: 'var(--color-warning)' }}
                        >
                          <KeyRound size={12} />
                          {t('mcp.configureSecretsNow')}
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={() => openDistributeDialog(srv)}
                          className="btn-secondary flex items-center gap-1 text-xs px-2.5 py-1 rounded-lg"
                        >
                          <Share2 size={12} />
                          {t('mcp.manageDistribute')}
                        </button>
                      )}

                      <div className="flex items-center gap-1">
                        {!srv.readyToPush && (srv.pushedAgents ?? []).length > 0 && (
                          <button
                            type="button"
                            onClick={() => openDistributeDialog(srv)}
                            className="p-1.5 rounded-lg transition-colors"
                            style={{ color: 'var(--text-muted)' }}
                            title={t('mcp.manageDistribute')}
                          >
                            <Share2 size={13} />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => void handleToggleEnabled(srv)}
                          className="p-1.5 rounded-lg transition-colors"
                          style={{ color: srv.enabled ? 'var(--color-success)' : 'var(--text-muted)' }}
                          title={srv.enabled ? t('mcp.disableServer') : t('mcp.enableServer')}
                        >
                          <Power size={13} />
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setDeleteTarget(srv)
                            setDeleteAlsoAgents(true)
                          }}
                          className="p-1.5 rounded-lg transition-colors"
                          style={{ color: 'var(--color-error)' }}
                          title={t('common.delete')}
                        >
                          <Trash2 size={13} />
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* Right-Side Editor Drawer */}
      {drawerOpen && (
        <div
          className="fixed inset-0 z-40 flex justify-end"
          style={{ background: 'rgba(0,0,0,0.45)' }}
          onClick={() => !drawerSaving && setDrawerOpen(false)}
        >
          <div
            className="h-full w-full max-w-2xl flex flex-col shadow-2xl"
            style={{ background: 'var(--bg-surface)', borderLeft: '1px solid var(--border-base)' }}
            onClick={e => e.stopPropagation()}
          >
            <div className="px-6 py-4 flex items-center justify-between" style={{ borderBottom: '1px solid var(--border-base)' }}>
              <h3 className="text-base font-semibold flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
                <Plug size={16} style={{ color: 'var(--accent-primary)' }} />
                {draft.originalName ? t('mcp.editServer') : t('mcp.createServer')}
              </h3>
              <button
                type="button"
                onClick={() => setDrawerOpen(false)}
                className="p-1.5 rounded-lg"
                style={{ color: 'var(--text-muted)' }}
              >
                <X size={16} />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-5">
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div>
                  <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                    {t('mcp.fieldName')}
                  </label>
                  <input
                    value={draft.name}
                    onChange={e => setDraft(prev => ({ ...prev, name: e.target.value }))}
                    placeholder={t('mcp.fieldNamePlaceholder')}
                    className="input-base font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                    {t('mcp.fieldDesc')}
                  </label>
                  <input
                    value={draft.description}
                    onChange={e => setDraft(prev => ({ ...prev, description: e.target.value }))}
                    placeholder={t('mcp.fieldDescPlaceholder')}
                    className="input-base"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                  {t('mcp.fieldTransport')}
                </label>
                <div className="inline-flex rounded-xl p-1 gap-1" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}>
                  {([
                    ['stdio', t('mcp.transportStdio')],
                    ['http', t('mcp.transportHttp')],
                    ['sse', t('mcp.transportSse')],
                  ] as const).map(([val, label]) => (
                    <button
                      key={val}
                      type="button"
                      onClick={() => setDraft(prev => ({ ...prev, transport: val }))}
                      className="px-3 py-1.5 rounded-lg text-xs transition-all"
                      style={draft.transport === val ? {
                        background: 'var(--active-surface)',
                        color: 'var(--active-text)',
                        border: '1px solid var(--active-border)',
                      } : {
                        color: 'var(--text-muted)',
                      }}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>

              {draft.transport === 'stdio' ? (
                <>
                  <div>
                    <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                      {t('mcp.fieldCommand')}
                    </label>
                    <input
                      value={draft.command}
                      onChange={e => setDraft(prev => ({ ...prev, command: e.target.value }))}
                      placeholder={t('mcp.fieldCommandPlaceholder')}
                      className="input-base font-mono"
                    />
                  </div>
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
                  <div>
                    <label className="block text-xs mb-1.5" style={{ color: 'var(--text-muted)' }}>
                      {t('mcp.fieldUrl')}
                    </label>
                    <input
                      value={draft.url}
                      onChange={e => setDraft(prev => ({ ...prev, url: e.target.value }))}
                      placeholder={t('mcp.fieldUrlPlaceholder')}
                      className="input-base font-mono"
                    />
                  </div>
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

              {drawerError && (
                <div
                  className="rounded-xl px-3 py-2 text-xs break-all"
                  style={{ background: 'rgba(248,113,113,0.12)', border: '1px solid rgba(248,113,113,0.35)', color: 'var(--color-error)' }}
                >
                  {drawerError}
                </div>
              )}
            </div>

            <div className="px-6 py-4 flex items-center justify-end gap-3" style={{ borderTop: '1px solid var(--border-base)' }}>
              <button
                type="button"
                onClick={() => setDrawerOpen(false)}
                disabled={drawerSaving}
                className="btn-secondary px-4 py-2 rounded-lg text-sm"
              >
                {t('common.cancel')}
              </button>
              <button
                type="button"
                onClick={() => void handleSaveDraft()}
                disabled={drawerSaving || !draft.name.trim()}
                className="btn-primary px-5 py-2 rounded-lg text-sm disabled:opacity-50"
              >
                {drawerSaving ? t('common.saving') : t('common.save')}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Single-Card Distribution Dialog */}
      <AnimatedDialog
        open={Boolean(distTargetServer)}
        onClose={() => !distSaving && setDistTargetServer(null)}
        width="w-[480px] max-w-[calc(100vw-2rem)]"
      >
        {distTargetServer && (
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
                {t('mcp.distributeTitle', { name: distTargetServer.name })}
              </h3>
              <button type="button" onClick={() => setDistTargetServer(null)} style={{ color: 'var(--text-muted)' }}>
                <X size={16} />
              </button>
            </div>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('mcp.distributeHint')}</p>

            {!distTargetServer.readyToPush && (
              <div
                className="rounded-xl p-3 flex items-center justify-between gap-2 text-xs"
                style={{ background: 'rgba(251,191,36,0.14)', border: '1px solid rgba(251,191,36,0.35)', color: 'var(--color-warning)' }}
              >
                <span>
                  {t('mcp.missingSecretsGateTip', { keys: formatMCPMissingSecretKeys(distTargetServer.missingSecrets) })}
                </span>
                <button
                  type="button"
                  onClick={() => {
                    const name = distTargetServer.name
                    setDistTargetServer(null)
                    void openEditDrawer(name)
                  }}
                  className="shrink-0 px-2.5 py-1 rounded-lg font-medium"
                  style={{ background: 'rgba(251,191,36,0.22)' }}
                >
                  {t('mcp.configureSecretsNow')}
                </button>
              </div>
            )}

            <div className="space-y-2 max-h-72 overflow-y-auto">
              {targets.map(target => {
                const checked = distSelectedAgents.includes(target.agentName)
                const disableAdd = !checked && !distTargetServer.readyToPush
                return (
                  <label
                    key={target.agentName}
                    className={`flex items-center gap-3 p-2.5 rounded-xl border transition-all ${disableAdd ? 'opacity-45 cursor-not-allowed' : 'cursor-pointer'}`}
                    style={checked ? {
                      background: 'var(--accent-glow)',
                      borderColor: 'var(--border-accent)',
                    } : {
                      background: 'var(--bg-surface)',
                      borderColor: 'var(--border-base)',
                    }}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      disabled={disableAdd}
                      onChange={() =>
                        setDistSelectedAgents(prev =>
                          checked ? prev.filter(n => n !== target.agentName) : [...prev, target.agentName],
                        )
                      }
                    />
                    <ToolIcon name={target.agentName} size={22} />
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{target.agentName}</p>
                      <p className="text-[11px] font-mono truncate" style={{ color: 'var(--text-muted)' }}>
                        {target.mcpConfigPath}
                      </p>
                    </div>
                  </label>
                )
              })}
            </div>

            {distError && (
              <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
                {distError}
              </div>
            )}

            <div className="flex justify-end gap-3">
              <button type="button" onClick={() => setDistTargetServer(null)} className="btn-secondary px-4 py-2 rounded-lg text-sm">
                {t('common.cancel')}
              </button>
              <button
                type="button"
                disabled={distSaving || (distSelectedAgents.length > 0 && !distTargetServer.readyToPush)}
                onClick={() => void submitSingleDistribution(distTargetServer.name, distSelectedAgents, false)}
                className="btn-primary px-4 py-2 rounded-lg text-sm disabled:opacity-50"
              >
                {distSaving ? t('common.saving') : t('common.confirm')}
              </button>
            </div>
          </div>
        )}
      </AnimatedDialog>

      {/* Paste JSON Import Dialog */}
      <AnimatedDialog
        open={pasteOpen}
        onClose={() => !pasteBusy && setPasteOpen(false)}
        width="w-[680px] max-w-[calc(100vw-2rem)]"
      >
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('mcp.pasteTitle')}
            </h3>
            <button type="button" onClick={() => setPasteOpen(false)} style={{ color: 'var(--text-muted)' }}>
              <X size={16} />
            </button>
          </div>
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('mcp.pasteHint')}</p>

          <textarea
            rows={7}
            value={rawSnippet}
            onChange={e => setRawSnippet(e.target.value)}
            placeholder={t('mcp.pastePlaceholder')}
            className="input-base font-mono text-xs"
          />

          <div className="flex items-center justify-between gap-2">
            <label className="flex items-center gap-2 text-xs cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
              <input
                type="checkbox"
                checked={pasteOverwrite}
                onChange={e => {
                  const next = e.target.checked
                  setPasteOverwrite(next)
                  if (next) {
                    setParsedItems(prev => prev.map(p => ({ ...p, selected: true })))
                  }
                }}
              />
              {t('mcp.overwriteExisting')}
            </label>
            <button
              type="button"
              onClick={() => void handleParseSnippet()}
              disabled={pasteBusy || !rawSnippet.trim()}
              className="btn-secondary px-3 py-1.5 rounded-lg text-xs disabled:opacity-50"
            >
              {t('mcp.parseAction')}
            </button>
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
                    <input
                      type="checkbox"
                      checked={item.selected}
                      onChange={e =>
                        setParsedItems(prev =>
                          prev.map((p, i) => (i === idx ? { ...p, selected: e.target.checked } : p)),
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
                            type={row.secret && !row.revealed ? 'password' : 'text'}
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

          {pasteError && (
            <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
              {pasteError}
            </div>
          )}

          <div className="flex justify-end gap-3">
            <button type="button" onClick={() => setPasteOpen(false)} className="btn-secondary px-4 py-2 rounded-lg text-sm">
              {t('common.cancel')}
            </button>
            <button
              type="button"
              disabled={pasteBusy || parsedItems.filter(p => p.selected).length === 0}
              onClick={() => void handleImportParsed()}
              className="btn-primary px-4 py-2 rounded-lg text-sm disabled:opacity-50"
            >
              {t('mcp.importSelected', { count: parsedItems.filter(p => p.selected).length })}
            </button>
          </div>
        </div>
      </AnimatedDialog>

      {/* Scan Local Agents Import Dialog */}
      <AnimatedDialog
        open={scanOpen}
        onClose={() => !scanBusy && setScanOpen(false)}
        width="w-[680px] max-w-[calc(100vw-2rem)]"
      >
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('mcp.scanTitle')}
            </h3>
            <button type="button" onClick={() => setScanOpen(false)} style={{ color: 'var(--text-muted)' }}>
              <X size={16} />
            </button>
          </div>
          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('mcp.scanHint')}</p>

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
                      <input
                        type="checkbox"
                        checked={item.selected}
                        onChange={e =>
                          setScannedItems(prev =>
                            prev.map((s, i) => (i === idx ? { ...s, selected: e.target.checked } : s)),
                          )
                        }
                      />
                      <ToolIcon name={item.agentName} size={18} />
                      <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{item.agentName}</span>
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

          <div className="space-y-1.5">
            <label className="flex items-center gap-2 text-xs cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
              <input
                type="checkbox"
                checked={scanAdoptManaged}
                onChange={e => setScanAdoptManaged(e.target.checked)}
              />
              {t('mcp.adoptManaged')}
            </label>
            <label className="flex items-center gap-2 text-xs cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
              <input
                type="checkbox"
                checked={scanOverwrite}
                onChange={e => setScanOverwrite(e.target.checked)}
              />
              {t('mcp.overwriteExisting')}
            </label>
          </div>

          {scanError && (
            <div className="rounded-lg px-3 py-2 text-xs break-all" style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}>
              {scanError}
            </div>
          )}

          <div className="flex justify-end gap-3">
            <button type="button" onClick={() => setScanOpen(false)} className="btn-secondary px-4 py-2 rounded-lg text-sm">
              {t('common.cancel')}
            </button>
            <button
              type="button"
              disabled={scanBusy || scannedItems.filter(s => s.selected).length === 0}
              onClick={() => void handleImportScanned()}
              className="btn-primary px-4 py-2 rounded-lg text-sm disabled:opacity-50"
            >
              {t('mcp.importSelected', { count: scannedItems.filter(s => s.selected).length })}
            </button>
          </div>
        </div>
      </AnimatedDialog>

      {/* Conflict Confirmation Dialog */}
      <AnimatedDialog
        open={Boolean(pendingConflicts)}
        onClose={() => setPendingConflicts(null)}
        width="w-[460px] max-w-[calc(100vw-2rem)]"
        zIndex={60}
      >
        {pendingConflicts && (
          <div className="space-y-4">
            <div className="flex items-center gap-2">
              <AlertTriangle size={18} style={{ color: 'var(--color-warning)' }} />
              <h3 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
                {t('mcp.conflictTitle')}
              </h3>
            </div>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('mcp.conflictDesc')}</p>
            <div
              className="rounded-xl p-3 space-y-1.5 max-h-44 overflow-y-auto"
              style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
            >
              {pendingConflicts.conflicts.map((c, idx) => (
                <div key={`${c.agentName}-${c.serverName}-${idx}`} className="flex items-center gap-2 text-xs">
                  <ToolIcon name={c.agentName} size={16} />
                  <span style={{ color: 'var(--text-secondary)' }}>{c.agentName}</span>
                  <span style={{ color: 'var(--text-muted)' }}>→</span>
                  <span className="font-mono font-semibold" style={{ color: 'var(--text-primary)' }}>{c.serverName}</span>
                </div>
              ))}
            </div>
            <div className="flex justify-end gap-3">
              {pendingConflicts.kind === 'batch' ? (
                <>
                  <button
                    type="button"
                    onClick={() => void executeBatchPush(false)}
                    className="btn-secondary px-4 py-2 rounded-lg text-sm"
                  >
                    {t('mcp.conflictSkip')}
                  </button>
                  <button
                    type="button"
                    onClick={() => void executeBatchPush(true)}
                    className="btn-primary px-4 py-2 rounded-lg text-sm"
                  >
                    {t('mcp.conflictOverwrite')}
                  </button>
                </>
              ) : (
                <>
                  <button
                    type="button"
                    onClick={() => setPendingConflicts(null)}
                    className="btn-secondary px-4 py-2 rounded-lg text-sm"
                  >
                    {t('common.cancel')}
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      void submitSingleDistribution(
                        pendingConflicts.serverName!,
                        pendingConflicts.agentNames ?? [],
                        true,
                      )
                    }
                    className="btn-primary px-4 py-2 rounded-lg text-sm"
                  >
                    {t('mcp.conflictOverwrite')}
                  </button>
                </>
              )}
            </div>
          </div>
        )}
      </AnimatedDialog>

      {/* Delete Server Dialog */}
      <AnimatedDialog
        open={Boolean(deleteTarget)}
        onClose={() => !deleting && setDeleteTarget(null)}
        width="w-[440px] max-w-[calc(100vw-2rem)]"
      >
        {deleteTarget && (
          <div className="space-y-4">
            <h3 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('mcp.deleteServerTitle', { name: deleteTarget.name })}
            </h3>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
              {t('mcp.deleteServerDesc')}
            </p>
            <label className="flex items-center gap-2 text-xs cursor-pointer" style={{ color: 'var(--text-secondary)' }}>
              <input
                type="checkbox"
                checked={deleteAlsoAgents}
                onChange={e => setDeleteAlsoAgents(e.target.checked)}
              />
              {t('mcp.deleteAlsoRemoveAgents')}
            </label>
            <div className="flex justify-end gap-3">
              <button type="button" onClick={() => setDeleteTarget(null)} className="btn-secondary px-4 py-2 rounded-lg text-sm">
                {t('common.cancel')}
              </button>
              <button
                type="button"
                disabled={deleting}
                onClick={() => void confirmDelete()}
                className="px-4 py-2 rounded-lg text-sm text-white disabled:opacity-50"
                style={{ background: 'var(--color-error)' }}
              >
                {t('common.delete')}
              </button>
            </div>
          </div>
        )}
      </AnimatedDialog>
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
      <div className="flex items-center justify-between">
        <label className="text-xs" style={{ color: 'var(--text-muted)' }}>{title}</label>
        <button
          type="button"
          onClick={() => onChange([...rows, { key: '', value: '', secret: false, revealed: false }])}
          className="btn-secondary flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs"
        >
          <Plus size={12} />
          {t('mcp.addKvRow')}
        </button>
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

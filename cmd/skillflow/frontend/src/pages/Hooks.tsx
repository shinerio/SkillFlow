import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Code2,
  Copy,
  Eye,
  EyeOff,
  FileCode2,
  FolderOpen,
  KeyRound,
  Lock,
  Play,
  Plus,
  RefreshCw,
  Save,
  Search,
  Send,
  Shield,
  ShieldOff,
  Sparkles,
  Star,
  Terminal,
  Trash2,
  Upload,
  Webhook,
  X,
} from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { toast } from '@/components/liquid-glass/glass-toast'
import { VaultDialog, type VaultDialogMode } from '../components/VaultDialog'
import { useLanguage } from '../contexts/LanguageContext'
import { isWeb, shell } from '../lib/shell'
import { groupTargetsByHost } from '../lib/remoteHosts'
import {
  CAPABILITY_OPTIONS,
  HOOK_EVENTS,
  OVERRIDE_AGENT_KINDS,
  cleanAgentOverrides,
  createKVRow,
  defaultDryRunStdin,
  emptyHookDraft,
  filterHooksList,
  kvRowsToMap,
  mapToKVRows,
  pickNextSelectedHookID,
  validateUploadedScriptContent,
  type HookKVRow,
} from '../lib/hooksState'
import {
  AdoptAgentHooks,
  DeleteHook,
  DeleteHookScript,
  DryRunHook,
  GetAgentHooksPreview,
  GetHookDetail,
  GetHookDir,
  GetVaultStatus,
  ImportHookPreset,
  ListHookPresets,
  ListHookPushTargets,
  ListHooks,
  PushHookToTarget,
  PushHooksTarget,
  ReadHookScript,
  RemoveHookFromTarget,
  SaveHook,
  SaveHookScript,
  SaveHookTargetConfig,
  ScanAllAgentHooks,
  SetHookEnabled,
  type AgentHookOverride,
  type AgentHooksPreview,
  type HookDefinition,
  type HookDetail,
  type HookDryRunResult,
  type HookEvent,
  type HookHandlerType,
  type HookPreset,
  type HookSummary,
  type HookTargetStatus,
  type ObservedNativeHook,
  type PushHookTargetResult,
  type VaultStatus,
} from '../lib/backend'

export default function Hooks() {
  const { t } = useLanguage()
  const navigate = useNavigate()

  const [hooks, setHooks] = useState<HookSummary[]>([])
  const [targets, setTargets] = useState<HookTargetStatus[]>([])
  const [presets, setPresets] = useState<HookPreset[]>([])
  const [vaultStatus, setVaultStatus] = useState<VaultStatus>({ initialized: false, unlocked: false })
  const [loading, setLoading] = useState(true)

  const [search, setSearch] = useState('')
  const [selectedCategory, setSelectedCategory] = useState<string>('__all__')
  const [selectedHookID, setSelectedHookID] = useState<string | null>(null)
  const [detailTab, setDetailTab] = useState<'editor' | 'targets' | 'dryrun'>('editor')

  // Editor state
  const [isCreating, setIsCreating] = useState(false)
  const [draft, setDraft] = useState<HookDefinition>(emptyHookDraft())
  const [detail, setDetail] = useState<HookDetail | null>(null)
  const [envRows, setEnvRows] = useState<HookKVRow[]>([])
  const [headerRows, setHeaderRows] = useState<HookKVRow[]>([])
  const [secretEnvRows, setSecretEnvRows] = useState<HookKVRow[]>([])
  const [secretHeaderRows, setSecretHeaderRows] = useState<HookKVRow[]>([])
  const [secretsTouched, setSecretsTouched] = useState(false)
  const [showSecrets, setShowSecrets] = useState(false)
  const [isDirty, setIsDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)
  const [showOverrides, setShowOverrides] = useState(false)
  const [newOverrideAgent, setNewOverrideAgent] = useState('claude-code')

  // Script editor state
  const [activeScriptName, setActiveScriptName] = useState<string | null>(null)
  const [scriptContent, setScriptContent] = useState('')
  const [isScriptDirty, setIsScriptDirty] = useState(false)
  const [scriptBusy, setScriptBusy] = useState(false)
  const [scriptLoading, setScriptLoading] = useState(false)
  const [newScriptName, setNewScriptName] = useState('')
  const [showNewScript, setShowNewScript] = useState(false)
  const [pendingDeleteScript, setPendingDeleteScript] = useState<string | null>(null)
  const fileUploadRef = useRef<HTMLInputElement | null>(null)

  // Unsaved changes navigation confirmation
  const [pendingAction, setPendingAction] = useState<(() => void) | null>(null)

  // Dialogs
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('unlock')
  const [showPresetsDialog, setShowPresetsDialog] = useState(false)
  const [importingPresetID, setImportingPresetID] = useState<string | null>(null)
  const [pendingOverwritePreset, setPendingOverwritePreset] = useState<HookPreset | null>(null)

  const [showAdoptDialog, setShowAdoptDialog] = useState(false)
  const [scannedHooks, setScannedHooks] = useState<ObservedNativeHook[]>([])
  const [adoptScanError, setAdoptScanError] = useState('')
  const [adoptSelected, setAdoptSelected] = useState<Set<string>>(new Set())
  const [scanning, setScanning] = useState(false)
  const [adopting, setAdopting] = useState(false)

  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [deleteRemoveFromAgents, setDeleteRemoveFromAgents] = useState(true)
  const [deleting, setDeleting] = useState(false)

  const [previewTarget, setPreviewTarget] = useState<AgentHooksPreview | null>(null)
  const [previewBusyHookId, setPreviewBusyHookId] = useState<string | null>(null)
  const [pushConflictsByAgent, setPushConflictsByAgent] = useState<Record<string, {
    res: PushHookTargetResult
    action: 'push-hook' | 'remove-hook' | 'sync-target'
    hookId?: string
  }>>({})
  const [pushingAgent, setPushingAgent] = useState<string | null>(null)
  const [busyTargets, setBusyTargets] = useState<Record<string, boolean>>({})

  // Dry-run state
  const [dryRunStdin, setDryRunStdin] = useState('')
  const [dryRunExecHTTP, setDryRunExecHTTP] = useState(false)
  const [dryRunning, setDryRunning] = useState(false)
  const [dryRunResult, setDryRunResult] = useState<HookDryRunResult | null>(null)

  // Monotonic request IDs to discard out-of-order GetHookDetail / ReadHookScript responses
  const detailReqIDRef = useRef(0)
  const scriptReqIDRef = useRef(0)
  const selectedHookIDRef = useRef<string | null>(null)
  selectedHookIDRef.current = selectedHookID
  const activeScriptNameRef = useRef<string | null>(null)
  activeScriptNameRef.current = activeScriptName
  const isCreatingRef = useRef(isCreating)
  isCreatingRef.current = isCreating

  const loadAll = useCallback(async (preferredHookID?: string | null) => {
    setLoading(true)
    try {
      const [hList, tList, pList, vStatus] = await Promise.all([
        ListHooks(),
        ListHookPushTargets(),
        ListHookPresets(),
        GetVaultStatus(),
      ])
      const nextHooks = hList ?? []
      setHooks(nextHooks)
      setTargets(tList ?? [])
      setPresets(pList ?? [])
      setVaultStatus(vStatus ?? { initialized: false, unlocked: false })
      setSelectedHookID(prev => {
        const candidate = preferredHookID !== undefined ? preferredHookID : prev
        return pickNextSelectedHookID(nextHooks, candidate, isCreatingRef.current)
      })
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadAll()
  }, [loadAll])

  const loadHookDetail = useCallback(async (
    id: string,
    opts?: { preserveDraft?: boolean; preserveScript?: boolean },
  ) => {
    const reqID = ++detailReqIDRef.current
    setDetailLoading(true)
    try {
      const d = await GetHookDetail(id)
      if (reqID !== detailReqIDRef.current) return
      setDetail(d)
      if (!opts?.preserveDraft) {
        setDraft({
          ...d.hook,
          matcher: d.hook.matcher ?? { capabilities: [], pattern: '' },
          handler: d.hook.handler ?? { type: 'command', command: '' },
          agentOverrides: d.hook.agentOverrides ?? {},
        })
        setEnvRows(mapToKVRows(d.hook.env))
        setHeaderRows(mapToKVRows(d.hook.handler?.headers))
        setSecretEnvRows(d.vaultLocked ? mapToKVRows(undefined, d.hook.secretEnvKeys) : mapToKVRows(d.secretEnv, d.hook.secretEnvKeys))
        setSecretHeaderRows(d.vaultLocked ? mapToKVRows(undefined, d.hook.secretHeaderKeys) : mapToKVRows(d.secretHeaders, d.hook.secretHeaderKeys))
        setSecretsTouched(false)
        setShowSecrets(false)
        setIsDirty(false)
        setShowOverrides(Object.keys(d.hook.agentOverrides ?? {}).length > 0)
        setDryRunStdin(defaultDryRunStdin(d.hook.event))
        setDryRunResult(null)
      }
      if (!opts?.preserveScript) {
        setIsScriptDirty(false)
        const scripts = d.scripts ?? []
        if (scripts.length > 0) {
          const curActive = activeScriptNameRef.current
          const nextScript = curActive && scripts.includes(curActive) ? curActive : scripts[0]
          setActiveScriptName(nextScript)
          const sReqID = ++scriptReqIDRef.current
          setScriptLoading(true)
          try {
            const content = await ReadHookScript(id, nextScript)
            if (reqID !== detailReqIDRef.current || sReqID !== scriptReqIDRef.current) return
            setScriptContent(content)
          } catch {
            if (reqID === detailReqIDRef.current && sReqID === scriptReqIDRef.current) {
              setScriptContent('')
            }
          } finally {
            if (sReqID === scriptReqIDRef.current) setScriptLoading(false)
          }
        } else {
          scriptReqIDRef.current++
          setActiveScriptName(null)
          setScriptContent('')
          setScriptLoading(false)
        }
      }
    } catch (e: any) {
      if (reqID !== detailReqIDRef.current) return
      toast.error(String(e?.message ?? e))
    } finally {
      if (reqID === detailReqIDRef.current) setDetailLoading(false)
    }
  }, [])

  useEffect(() => {
    if (selectedHookID && !isCreating) {
      void loadHookDetail(selectedHookID)
    }
  }, [selectedHookID, isCreating, loadHookDetail])

  const categories = useMemo(() => {
    const set = new Set<string>()
    for (const h of hooks) {
      if (h.category) set.add(h.category)
    }
    return Array.from(set).sort()
  }, [hooks])

  const filteredHooks = useMemo(
    () => filterHooksList(hooks, search, selectedCategory),
    [hooks, search, selectedCategory],
  )

  const groupedTargets = useMemo(
    () => groupTargetsByHost(targets, t('hooks.localHostLabel')),
    [targets, t],
  )

  const hookNameById = useMemo(() => {
    const map = new Map<string, string>()
    for (const h of hooks) {
      map.set(h.id, h.name || h.id)
    }
    return map
  }, [hooks])

  const selectedHookSummary = useMemo(
    () => (selectedHookID ? hooks.find(h => h.id === selectedHookID) ?? null : null),
    [hooks, selectedHookID],
  )

  const confirmIfDirty = (action: () => void) => {
    if (isDirty || isScriptDirty) {
      setPendingAction(() => action)
      return
    }
    action()
  }

  const startNewHook = () => {
    confirmIfDirty(() => {
      detailReqIDRef.current++
      setIsCreating(true)
      setSelectedHookID(null)
      setDetail(null)
      const fresh = emptyHookDraft()
      setDraft(fresh)
      setEnvRows([])
      setHeaderRows([])
      setSecretEnvRows([])
      setSecretHeaderRows([])
      setSecretsTouched(false)
      setShowSecrets(false)
      setIsDirty(false)
      setIsScriptDirty(false)
      setShowOverrides(false)
      setActiveScriptName(null)
      setScriptContent('')
      setDryRunStdin(defaultDryRunStdin(fresh.event))
      setDryRunResult(null)
      setDetailTab('editor')
    })
  }

  const selectHook = (hookID: string) => {
    if (!isCreating && selectedHookID === hookID) return
    confirmIfDirty(() => {
      // Clear stale detail/script buffers immediately so mutations cannot write the previous hook's script into the newly selected hook.
      detailReqIDRef.current++
      scriptReqIDRef.current++
      setDetail(null)
      setActiveScriptName(null)
      setScriptContent('')
      setIsScriptDirty(false)
      setDetailLoading(true)
      setIsCreating(false)
      setSelectedHookID(hookID)
    })
  }

  const validateKVSection = (
    rows: readonly HookKVRow[],
    options?: { isEnvKey?: boolean; caseInsensitiveKeys?: boolean },
  ): Record<string, string> | null => {
    const parsed = kvRowsToMap(rows, options)
    if (parsed.emptyKeyRows.length > 0) {
      toast.error(t('hooks.kvEmptyKeyRows', { rows: parsed.emptyKeyRows.join(', ') }))
      return null
    }
    if (parsed.invalidKeys.length > 0) {
      toast.error(t('hooks.kvInvalidEnvKeys', { keys: parsed.invalidKeys.join(', ') }))
      return null
    }
    if (parsed.duplicateKeys.length > 0) {
      toast.error(t('hooks.kvDuplicateKeys', { keys: parsed.duplicateKeys.join(', ') }))
      return null
    }
    return parsed.map
  }

  const handleSaveHook = async () => {
    const parsedEnvMap = validateKVSection(envRows, { isEnvKey: true })
    if (!parsedEnvMap) return
    const parsedHeadersMap = draft.handler.type === 'http'
      ? validateKVSection(headerRows, { caseInsensitiveKeys: true })
      : {}
    if (!parsedHeadersMap) return
    const parsedSecEnvMap = secretsTouched
      ? validateKVSection(secretEnvRows, { isEnvKey: true })
      : {}
    if (!parsedSecEnvMap) return
    const parsedSecHeadersMap = secretsTouched && draft.handler.type === 'http'
      ? validateKVSection(secretHeaderRows, { caseInsensitiveKeys: true })
      : {}
    if (!parsedSecHeadersMap) return

    setSaving(true)
    try {
      const nextHook: HookDefinition = {
        ...draft,
        env: parsedEnvMap,
        agentOverrides: cleanAgentOverrides(draft.agentOverrides),
        handler: {
          ...draft.handler,
          headers: draft.handler.type === 'http' ? parsedHeadersMap : undefined,
        },
      }
      const prevID = isCreating ? '' : (detail?.hook.id ?? '')
      const saved = await SaveHook({
        originalId: prevID,
        hook: nextHook,
        secretEnv: secretsTouched ? parsedSecEnvMap : undefined,
        secretHeaders: secretsTouched ? (draft.handler.type === 'http' ? parsedSecHeadersMap : {}) : undefined,
        updateSecrets: secretsTouched,
        allowOverwrite: !isCreating && prevID === nextHook.id,
      })
      toast.success(t('hooks.saved'))
      setIsDirty(false)
      setIsCreating(false)
      const idChanged = saved.id !== selectedHookID
      await loadAll(saved.id)
      if (!idChanged) {
        await loadHookDetail(saved.id, { preserveScript: isScriptDirty })
      }
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setSaving(false)
    }
  }

  const handleToggleEnabled = async (h: HookSummary) => {
    try {
      await SetHookEnabled(h.id, !h.enabled)
      await loadAll()
      if (selectedHookID === h.id) {
        await loadHookDetail(h.id, { preserveDraft: isDirty, preserveScript: isScriptDirty })
      }
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    }
  }

  const handleDeleteHook = async () => {
    if (!selectedHookID || deleting) return
    setDeleting(true)
    try {
      await DeleteHook(selectedHookID, deleteRemoveFromAgents)
      toast.success(t('hooks.deleted'))
      setShowDeleteDialog(false)
      setIsDirty(false)
      setIsScriptDirty(false)
      setDetail(null)
      await loadAll(null)
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setDeleting(false)
    }
  }

  const handleImportPreset = async (preset: HookPreset, overwrite = false) => {
    if (importingPresetID) return
    setImportingPresetID(preset.id)
    try {
      const saved = await ImportHookPreset(preset.id, overwrite)
      toast.success(t('hooks.presetImported', { name: preset.name }))
      setPendingOverwritePreset(null)
      setShowPresetsDialog(false)
      setIsCreating(false)
      setIsDirty(false)
      setIsScriptDirty(false)
      const sameID = saved.id === selectedHookID
      await loadAll(saved.id)
      if (sameID) {
        await loadHookDetail(saved.id)
      }
    } catch (e: any) {
      const msg = String(e?.message ?? e)
      if (!overwrite && msg.toLowerCase().includes('already exists')) {
        setPendingOverwritePreset(preset)
      } else {
        toast.error(msg)
      }
    } finally {
      setImportingPresetID(null)
    }
  }

  const handleOpenAdopt = async () => {
    setShowAdoptDialog(true)
    setScanning(true)
    setAdoptScanError('')
    try {
      const found = await ScanAllAgentHooks()
      setScannedHooks(found ?? [])
      setAdoptSelected(new Set((found ?? []).map(f => `${f.agentName}::${f.signature}`)))
    } catch (e: any) {
      setScannedHooks([])
      setAdoptScanError(String(e?.message ?? e))
    } finally {
      setScanning(false)
    }
  }

  const handleAdoptConfirm = async () => {
    if (adopting) return
    const items = scannedHooks
      .filter(h => adoptSelected.has(`${h.agentName}::${h.signature}`))
      .map(h => ({ agentName: h.agentName, signature: h.signature }))
    if (items.length === 0) return
    setAdopting(true)
    try {
      const res = await AdoptAgentHooks(items)
      if (res.imported > 0) {
        toast.success(t('hooks.adoptedCount', { count: res.imported }))
      }
      if (res.errors && res.errors.length > 0) {
        toast.error(res.errors.join('; '))
      }
      setShowAdoptDialog(false)
      const nextID = res.hookIds && res.hookIds.length > 0 ? res.hookIds[0] : undefined
      if (nextID) setIsCreating(false)
      await loadAll(nextID)
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setAdopting(false)
    }
  }

  const handleSelectScript = async (name: string) => {
    if (!selectedHookID || detail?.hook.id !== selectedHookID || name === activeScriptName) return
    const runSwitch = () => {
      const targetHookID = selectedHookID
      const sReqID = ++scriptReqIDRef.current
      setActiveScriptName(name)
      setScriptContent('')
      setIsScriptDirty(false)
      setScriptLoading(true)
      void (async () => {
        try {
          const content = await ReadHookScript(targetHookID, name)
          if (sReqID !== scriptReqIDRef.current || selectedHookIDRef.current !== targetHookID) return
          setScriptContent(content)
        } catch (e: any) {
          if (sReqID !== scriptReqIDRef.current || selectedHookIDRef.current !== targetHookID) return
          toast.error(String(e?.message ?? e))
        } finally {
          if (sReqID === scriptReqIDRef.current) setScriptLoading(false)
        }
      })()
    }
    if (isScriptDirty) {
      setPendingAction(() => runSwitch)
      return
    }
    runSwitch()
  }

  const handleSaveScript = async () => {
    if (!selectedHookID || detail?.hook.id !== selectedHookID || !activeScriptName || scriptBusy || scriptLoading || detailLoading) return
    setScriptBusy(true)
    try {
      await SaveHookScript(selectedHookID, activeScriptName, scriptContent)
      setIsScriptDirty(false)
      toast.success(t('hooks.scriptSaved', { name: activeScriptName }))
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setScriptBusy(false)
    }
  }

  const handleCreateScript = async () => {
    if (!selectedHookID || detail?.hook.id !== selectedHookID || !newScriptName.trim() || scriptBusy || detailLoading) return
    const name = newScriptName.trim()
    if ((detail?.scripts ?? []).some(s => s.toLowerCase() === name.toLowerCase())) {
      toast.error(t('hooks.scriptAlreadyExists', { name }))
      return
    }
    const targetHookID = selectedHookID
    const starter = '#!/bin/sh\nset -eu\ncat >/dev/null\nexit 0\n'
    setScriptBusy(true)
    try {
      await SaveHookScript(targetHookID, name, starter)
      setNewScriptName('')
      setShowNewScript(false)
      setActiveScriptName(name)
      setScriptContent(starter)
      setIsScriptDirty(false)
      await loadHookDetail(targetHookID, { preserveDraft: isDirty, preserveScript: true })
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setScriptBusy(false)
    }
  }

  const handleUploadScript = async (file: File) => {
    if (!selectedHookID || detail?.hook.id !== selectedHookID || scriptBusy || detailLoading) return
    const targetHookID = selectedHookID
    setScriptBusy(true)
    try {
      const text = await file.text()
      const check = validateUploadedScriptContent(file.name, file.size, text)
      if (!check.ok) {
        if (check.reason === 'too_large') toast.error(t('hooks.scriptTooLarge'))
        else if (check.reason === 'binary') toast.error(t('hooks.scriptBinaryRejected'))
        else toast.error(t('hooks.scriptInvalidName'))
        return
      }
      await SaveHookScript(targetHookID, file.name, text)
      setActiveScriptName(file.name)
      setScriptContent(text)
      setIsScriptDirty(false)
      toast.success(t('hooks.scriptUploaded', { name: file.name }))
      await loadHookDetail(targetHookID, { preserveDraft: isDirty, preserveScript: true })
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setScriptBusy(false)
    }
  }

  const handleDeleteScript = async (name: string) => {
    if (!selectedHookID || detail?.hook.id !== selectedHookID || scriptBusy || detailLoading) return
    const targetHookID = selectedHookID
    setScriptBusy(true)
    try {
      await DeleteHookScript(targetHookID, name)
      setPendingDeleteScript(null)
      const preserveOtherScript = isScriptDirty && activeScriptName !== name
      if (activeScriptName === name) {
        setIsScriptDirty(false)
      }
      await loadHookDetail(targetHookID, { preserveDraft: isDirty, preserveScript: preserveOtherScript })
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setScriptBusy(false)
    }
  }

  const handleOpenHookDir = async () => {
    if (!selectedHookID) return
    try {
      const dir = await GetHookDir(selectedHookID)
      await shell.OpenPath(dir)
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    }
  }

  const handleUpdateTargetFlags = async (target: HookTargetStatus, autoPush: boolean, allowSecretPush: boolean) => {
    if (busyTargets[target.agentName]) return
    setBusyTargets(prev => ({ ...prev, [target.agentName]: true }))
    try {
      await SaveHookTargetConfig(target.agentName, autoPush, allowSecretPush, target.selectedHookIds ?? [])
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setBusyTargets(prev => ({ ...prev, [target.agentName]: false }))
    }
  }

  const handlePushTarget = async (agentName: string, forceOverwrite = false) => {
    setPushingAgent(agentName)
    try {
      const res = await PushHooksTarget(agentName, forceOverwrite)
      if (res.conflicts && res.conflicts.length > 0) {
        setPushConflictsByAgent(prev => ({ ...prev, [agentName]: { res, action: 'sync-target' } }))
        toast.error(t('hooks.pushDriftToast', { agent: agentName, count: res.conflicts.length }))
      } else {
        setPushConflictsByAgent(prev => {
          const next = { ...prev }
          delete next[agentName]
          return next
        })
        toast.success(t('hooks.pushSuccessToast', { agent: agentName, count: res.managedCount }))
      }
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setPushingAgent(null)
    }
  }

  const handlePushHookToTarget = async (hookID: string, agentName: string, forceOverwrite = false) => {
    setPushingAgent(agentName)
    try {
      const res = await PushHookToTarget(hookID, agentName, forceOverwrite)
      if (res.conflicts && res.conflicts.length > 0) {
        setPushConflictsByAgent(prev => ({ ...prev, [agentName]: { res, action: 'push-hook', hookId: hookID } }))
        toast.error(t('hooks.pushDriftToast', { agent: agentName, count: res.conflicts.length }))
      } else {
        setPushConflictsByAgent(prev => {
          const next = { ...prev }
          delete next[agentName]
          return next
        })
        toast.success(t('hooks.pushHookSuccessToast', {
          agent: agentName,
          hook: hookNameById.get(hookID) ?? hookID,
        }))
      }
      await loadAll()
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setPushingAgent(null)
    }
  }

  const handleRemoveHookFromTarget = async (
    hookID: string,
    agentName: string,
    forceOverwrite = false,
    opts?: { refreshPreview?: boolean },
  ) => {
    setPushingAgent(agentName)
    if (opts?.refreshPreview) setPreviewBusyHookId(hookID)
    try {
      const res = await RemoveHookFromTarget(hookID, agentName, forceOverwrite)
      if (res.conflicts && res.conflicts.length > 0) {
        setPushConflictsByAgent(prev => ({ ...prev, [agentName]: { res, action: 'remove-hook', hookId: hookID } }))
        toast.error(t('hooks.pushDriftToast', { agent: agentName, count: res.conflicts.length }))
      } else {
        setPushConflictsByAgent(prev => {
          const next = { ...prev }
          delete next[agentName]
          return next
        })
        toast.success(t('hooks.removeHookSuccessToast', {
          agent: agentName,
          hook: hookNameById.get(hookID) ?? hookID,
        }))
      }
      await loadAll()
      if (opts?.refreshPreview) {
        const refreshed = await GetAgentHooksPreview(agentName)
        setPreviewTarget(refreshed)
      }
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setPushingAgent(null)
      if (opts?.refreshPreview) setPreviewBusyHookId(null)
    }
  }

  const handlePreviewTarget = async (agentName: string) => {
    try {
      const p = await GetAgentHooksPreview(agentName)
      setPreviewTarget(p)
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    }
  }

  const handleRunDryRun = async () => {
    if (!selectedHookID || dryRunning) return
    setDryRunning(true)
    try {
      const res = await DryRunHook({
        hookId: selectedHookID,
        stdinJson: dryRunStdin,
        executeHttp: dryRunExecHTTP,
      })
      setDryRunResult(res)
    } catch (e: any) {
      toast.error(String(e?.message ?? e))
    } finally {
      setDryRunning(false)
    }
  }

  const toggleCapability = (cap: string) => {
    const cur = draft.matcher?.capabilities ?? []
    const next = cur.includes(cap) ? cur.filter(c => c !== cap) : [...cur, cap]
    setDraft(prev => ({ ...prev, matcher: { ...(prev.matcher ?? {}), capabilities: next } }))
    setIsDirty(true)
  }

  const updateOverride = (agentKey: string, patch: Partial<AgentHookOverride>) => {
    setDraft(prev => ({
      ...prev,
      agentOverrides: {
        ...(prev.agentOverrides ?? {}),
        [agentKey]: { ...(prev.agentOverrides?.[agentKey] ?? {}), ...patch },
      },
    }))
    setIsDirty(true)
  }

  const removeOverride = (agentKey: string) => {
    setDraft(prev => {
      const next = { ...(prev.agentOverrides ?? {}) }
      delete next[agentKey]
      return { ...prev, agentOverrides: next }
    })
    setIsDirty(true)
  }

  const secretsDisabled = !vaultStatus.unlocked || Boolean(detail?.vaultLocked)
  const idRenameBlocked = !isCreating && Boolean(detail?.vaultLocked)
  const overrideKeys = Object.keys(draft.agentOverrides ?? {}).sort()

  return (
    <div className="flex flex-col h-full">
      {/* Header */}
      <div className="flex items-center justify-between gap-3 px-6 py-4 flex-wrap" style={{ borderBottom: '1px solid var(--border-base)' }}>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <Webhook size={18} style={{ color: 'var(--accent-primary)' }} />
            <h2 className="text-base font-semibold" style={{ color: 'var(--text-primary)' }}>{t('hooks.title')}</h2>
          </div>
          <p className="text-xs mt-0.5" style={{ color: 'var(--text-muted)' }}>{t('hooks.subtitle')}</p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <GlassButton size="sm" icon={<Sparkles />} iconPosition="start" onClick={() => setShowPresetsDialog(true)}>
            {t('hooks.presets')}
          </GlassButton>
          <GlassButton size="sm" icon={<RefreshCw />} iconPosition="start" onClick={() => void handleOpenAdopt()}>
            {t('hooks.adopt')}
          </GlassButton>
          <GlassButton size="sm" icon={<Star />} iconPosition="start" onClick={() => navigate('/starred/hook')}>
            {t('hooks.starredRepos')}
          </GlassButton>
          <GlassButton
            size="sm"
            material="tinted"
            className="bg-[var(--btn-primary-bg)] text-white"
            icon={<Plus />}
            iconPosition="start"
            onClick={startNewHook}
          >
            {t('hooks.newHook')}
          </GlassButton>
        </div>
      </div>

      {/* Main Split */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {/* Left Sidebar: Hook list */}
        <div
          className="w-72 shrink-0 flex flex-col min-h-0 overflow-hidden"
          style={{ borderRight: '1px solid var(--border-base)', background: 'var(--bg-surface)' }}
        >
          <div className="p-3 space-y-2" style={{ borderBottom: '1px solid var(--border-base)' }}>
            <div className="relative">
              <Search size={14} className="absolute left-2.5 top-2.5" style={{ color: 'var(--text-muted)' }} />
              <input
                value={search}
                onChange={e => setSearch(e.target.value)}
                placeholder={t('hooks.searchPlaceholder')}
                className="input-base w-full pl-8 pr-2.5 py-1.5 text-xs"
              />
            </div>
            <div className="flex gap-1 flex-wrap">
              <button
                type="button"
                onClick={() => setSelectedCategory('__all__')}
                className="px-2 py-0.5 rounded text-[11px] cursor-pointer"
                style={{
                  background: selectedCategory === '__all__' ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                  color: selectedCategory === '__all__' ? 'var(--accent-primary)' : 'var(--text-secondary)',
                }}
              >
                {t('hooks.allCategories')} ({hooks.length})
              </button>
              {categories.map(cat => (
                <button
                  type="button"
                  key={cat}
                  onClick={() => setSelectedCategory(cat)}
                  className="px-2 py-0.5 rounded text-[11px] cursor-pointer"
                  style={{
                    background: selectedCategory === cat ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                    color: selectedCategory === cat ? 'var(--accent-primary)' : 'var(--text-secondary)',
                  }}
                >
                  {cat}
                </button>
              ))}
            </div>
          </div>

          <div className="flex-1 overflow-y-auto p-2 space-y-1.5">
            {loading ? (
              <div className="p-4 text-xs text-center" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>
            ) : filteredHooks.length === 0 ? (
              <div className="p-4 text-xs text-center space-y-2" style={{ color: 'var(--text-muted)' }}>
                <Webhook size={24} className="mx-auto opacity-30" />
                <p>{t('hooks.empty')}</p>
              </div>
            ) : (
              filteredHooks.map(h => {
                const active = !isCreating && selectedHookID === h.id
                return (
                  <div
                    key={h.id}
                    role="button"
                    tabIndex={0}
                    onClick={() => selectHook(h.id)}
                    onKeyDown={e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); selectHook(h.id) } }}
                    className="rounded-lg p-2.5 cursor-pointer transition-all"
                    style={{
                      background: active ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                      border: `1px solid ${active ? 'var(--border-accent)' : 'var(--border-base)'}`,
                    }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-medium truncate" style={{ color: 'var(--text-primary)' }}>{h.name}</span>
                      <input
                        type="checkbox"
                        checked={h.enabled}
                        aria-label={t('hooks.enableToggleAria', { name: h.name })}
                        onClick={e => e.stopPropagation()}
                        onChange={() => void handleToggleEnabled(h)}
                      />
                    </div>
                    <div className="flex items-center gap-1.5 mt-1.5 flex-wrap">
                      <span className="px-1.5 py-0.5 rounded text-[10px] font-mono" style={{ background: 'var(--bg-surface)', color: 'var(--accent-primary)' }}>
                        {h.event}
                      </span>
                      <span className="px-1.5 py-0.5 rounded text-[10px] font-mono" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
                        {h.handlerType}
                      </span>
                      {h.hasSecrets && <Lock size={11} style={{ color: 'var(--color-warning)' }} />}
                      {h.scriptCount > 0 && (
                        <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                          {t('hooks.scriptCountLabel', { count: h.scriptCount })}
                        </span>
                      )}
                      {(h.pushedAgents?.length ?? 0) > 0 && (
                        <span className="text-[10px]" style={{ color: 'var(--color-success)' }}>
                          · {t('hooks.pushedCountLabel', { count: h.pushedAgents?.length ?? 0 })}
                        </span>
                      )}
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </div>

        {/* Right Content */}
        <div className="flex-1 flex flex-col min-w-0 overflow-hidden">
          <div className="px-6 py-3 flex items-center justify-between gap-3 flex-wrap" style={{ borderBottom: '1px solid var(--border-base)' }}>
            <GlassTabs
              aria-label={t('hooks.title')}
              value={detailTab}
              onValueChange={v => setDetailTab(v as any)}
              options={[
                { value: 'editor', label: t('hooks.tabEditor'), icon: <Code2 size={14} /> },
                { value: 'targets', label: t('hooks.tabTargets'), icon: <Send size={14} /> },
                { value: 'dryrun', label: t('hooks.tabDryRun'), icon: <Play size={14} /> },
              ]}
            />
            {detailTab === 'editor' && (selectedHookID || isCreating) && (
              <div className="flex items-center gap-2">
                {!isCreating && selectedHookID && (
                  <GlassButton size="sm" icon={<Trash2 />} onClick={() => setShowDeleteDialog(true)}>
                    {t('hooks.delete')}
                  </GlassButton>
                )}
                <GlassButton
                  size="sm"
                  material="tinted"
                  className="bg-[var(--btn-primary-bg)] text-white"
                  icon={<Save />}
                  disabled={saving}
                  onClick={() => void handleSaveHook()}
                >
                  {t('hooks.save')}
                </GlassButton>
              </div>
            )}
          </div>

          <div className="flex-1 overflow-y-auto p-6">
            {detailTab === 'editor' && (
              (!selectedHookID && !isCreating) ? (
                <div className="flex flex-col items-center justify-center h-64 text-sm" style={{ color: 'var(--text-muted)' }}>
                  <Webhook size={32} className="mb-2 opacity-30" />
                  <p>{t('hooks.empty')}</p>
                </div>
              ) : (
                <div className="max-w-4xl space-y-5">
                  {/* Basic metadata */}
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                    <label className="block space-y-1">
                      <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('hooks.fieldName')}</span>
                      <input
                        value={draft.name}
                        onChange={e => { setDraft(prev => ({ ...prev, name: e.target.value })); setIsDirty(true) }}
                        placeholder={t('hooks.fieldNamePlaceholder')}
                        className="input-base w-full"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('hooks.fieldId')}</span>
                      <input
                        value={draft.id}
                        disabled={idRenameBlocked}
                        title={idRenameBlocked ? t('hooks.renameLockedHint') : undefined}
                        onChange={e => { setDraft(prev => ({ ...prev, id: e.target.value })); setIsDirty(true) }}
                        placeholder={t('hooks.fieldIdPlaceholder')}
                        className="input-base w-full font-mono"
                      />
                      {idRenameBlocked && (
                        <span className="text-[11px]" style={{ color: 'var(--color-warning)' }}>{t('hooks.renameLockedHint')}</span>
                      )}
                    </label>
                    <label className="block space-y-1">
                      <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('hooks.fieldCategory')}</span>
                      <input
                        value={draft.category ?? ''}
                        onChange={e => { setDraft(prev => ({ ...prev, category: e.target.value })); setIsDirty(true) }}
                        placeholder={t('hooks.fieldCategoryPlaceholder')}
                        className="input-base w-full"
                      />
                    </label>
                  </div>

                  <label className="block space-y-1">
                    <span className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('hooks.fieldDescription')}</span>
                    <input
                      value={draft.description ?? ''}
                      onChange={e => { setDraft(prev => ({ ...prev, description: e.target.value })); setIsDirty(true) }}
                      placeholder={t('hooks.fieldDescriptionPlaceholder')}
                      className="input-base w-full"
                    />
                  </label>

                  {/* Event + Matcher */}
                  <div className="card-base p-4 space-y-3">
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldEvent')}</span>
                        <select
                          value={draft.event}
                          onChange={e => { setDraft(prev => ({ ...prev, event: e.target.value as HookEvent })); setIsDirty(true) }}
                          className="input-base w-full font-mono"
                        >
                          {HOOK_EVENTS.map(ev => <option key={ev} value={ev}>{ev}</option>)}
                        </select>
                      </label>
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldMatcherRegex')}</span>
                        <input
                          value={draft.matcher?.pattern ?? ''}
                          onChange={e => {
                            setDraft(prev => ({ ...prev, matcher: { ...(prev.matcher ?? {}), pattern: e.target.value } }))
                            setIsDirty(true)
                          }}
                          placeholder={t('hooks.fieldMatcherRegexPlaceholder')}
                          className="input-base w-full font-mono"
                        />
                      </label>
                    </div>
                    <div>
                      <span className="text-xs font-medium block mb-1.5" style={{ color: 'var(--text-secondary)' }}>
                        {t('hooks.fieldCapabilities')}
                      </span>
                      <div className="flex items-center gap-3 flex-wrap">
                        {CAPABILITY_OPTIONS.map(opt => {
                          const checked = (draft.matcher?.capabilities ?? []).includes(opt.id)
                          return (
                            <label key={opt.id} className="inline-flex items-center gap-1.5 text-xs font-mono cursor-pointer">
                              <input type="checkbox" checked={checked} onChange={() => toggleCapability(opt.id)} />
                              <span>{opt.label}</span>
                            </label>
                          )
                        })}
                      </div>
                    </div>
                  </div>

                  {/* Handler */}
                  <div className="card-base p-4 space-y-3">
                    <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldHandlerType')}</span>
                        <select
                          value={draft.handler.type}
                          onChange={e => {
                            const nextType = e.target.value as HookHandlerType
                            setDraft(prev => ({ ...prev, handler: { ...prev.handler, type: nextType } }))
                            if (nextType !== 'http') {
                              setHeaderRows([])
                              setSecretHeaderRows([])
                            }
                            setIsDirty(true)
                          }}
                          className="input-base w-full font-mono"
                        >
                          <option value="command">command</option>
                          <option value="http">http</option>
                          <option value="prompt">prompt</option>
                        </select>
                      </label>
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldTimeout')}</span>
                        <input
                          type="number"
                          min={0}
                          max={300}
                          value={draft.handler.timeoutSec ?? 10}
                          onChange={e => {
                            setDraft(prev => ({ ...prev, handler: { ...prev.handler, timeoutSec: Number(e.target.value) || 0 } }))
                            setIsDirty(true)
                          }}
                          className="input-base w-full font-mono"
                        />
                      </label>
                      <label className="flex items-center gap-2 pt-5 text-xs cursor-pointer">
                        <input
                          type="checkbox"
                          checked={Boolean(draft.handler.failClosed)}
                          onChange={e => {
                            setDraft(prev => ({ ...prev, handler: { ...prev.handler, failClosed: e.target.checked } }))
                            setIsDirty(true)
                          }}
                        />
                        <span>{t('hooks.fieldFailClosed')}</span>
                      </label>
                    </div>

                    {draft.handler.type === 'command' && (
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldCommand')}</span>
                        <input
                          value={draft.handler.command ?? ''}
                          onChange={e => {
                            setDraft(prev => ({ ...prev, handler: { ...prev.handler, command: e.target.value } }))
                            setIsDirty(true)
                          }}
                          placeholder={t('hooks.fieldCommandPlaceholder')}
                          className="input-base w-full font-mono"
                        />
                      </label>
                    )}

                    {draft.handler.type === 'http' && (
                      <div className="space-y-3">
                        <label className="block space-y-1">
                          <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldWebhookUrl')}</span>
                          <input
                            value={draft.handler.url ?? ''}
                            onChange={e => {
                              setDraft(prev => ({ ...prev, handler: { ...prev.handler, url: e.target.value } }))
                              setIsDirty(true)
                            }}
                            placeholder={t('hooks.fieldWebhookUrlPlaceholder')}
                            className="input-base w-full font-mono"
                          />
                        </label>
                        <HookKVEditor
                          title={t('hooks.fieldHeaders')}
                          rows={headerRows}
                          keyPlaceholder="X-Custom-Header"
                          valuePlaceholder={t('hooks.kvValuePlaceholder')}
                          emptyHint={t('hooks.kvEmptyHeaders')}
                          addLabel={t('hooks.kvAddHeader')}
                          deleteLabel={t('common.delete')}
                          onChange={rows => { setHeaderRows(rows); setIsDirty(true) }}
                        />
                      </div>
                    )}

                    {draft.handler.type === 'prompt' && (
                      <label className="block space-y-1">
                        <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.fieldPrompt')}</span>
                        <textarea
                          rows={3}
                          value={draft.handler.prompt ?? ''}
                          onChange={e => {
                            setDraft(prev => ({ ...prev, handler: { ...prev.handler, prompt: e.target.value } }))
                            setIsDirty(true)
                          }}
                          placeholder={t('hooks.fieldPromptPlaceholder')}
                          className="input-base w-full font-mono text-xs"
                        />
                      </label>
                    )}
                  </div>

                  {/* Env & Vault Secrets */}
                  <div className="card-base p-4 space-y-3">
                    <div className="flex items-start gap-2 rounded-lg p-2.5 text-xs" style={{ background: 'rgba(245,158,11,0.1)', color: 'var(--color-warning)' }}>
                      <Shield size={14} className="shrink-0 mt-0.5" />
                      <span>{t('hooks.secretNotice')}</span>
                    </div>

                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      {secretsDisabled ? (
                        <div className="flex items-center gap-2 text-xs flex-wrap" style={{ color: 'var(--text-muted)' }}>
                          <Lock size={13} />
                          <span>{t('hooks.vaultLockedHint')}</span>
                          <GlassButton
                            size="sm"
                            icon={<KeyRound />}
                            onClick={() => {
                              setVaultDialogMode(vaultStatus.initialized ? 'unlock' : 'init')
                              setVaultDialogOpen(true)
                            }}
                          >
                            {vaultStatus.initialized ? t('hooks.unlockVault') : t('hooks.initVault')}
                          </GlassButton>
                        </div>
                      ) : (
                        <GlassButton
                          size="sm"
                          icon={showSecrets ? <EyeOff /> : <Eye />}
                          onClick={() => setShowSecrets(v => !v)}
                        >
                          {showSecrets ? t('hooks.hideSecrets') : t('hooks.showSecrets')}
                        </GlassButton>
                      )}
                    </div>

                    <div className="space-y-4">
                      <HookKVEditor
                        title={t('hooks.fieldEnv')}
                        rows={envRows}
                        keyPlaceholder="LOG_LEVEL"
                        valuePlaceholder={t('hooks.kvValuePlaceholder')}
                        emptyHint={t('hooks.kvEmptyEnv')}
                        addLabel={t('hooks.kvAddEnv')}
                        deleteLabel={t('common.delete')}
                        onChange={rows => { setEnvRows(rows); setIsDirty(true) }}
                      />

                      <HookKVEditor
                        title={t('hooks.fieldSecretEnv')}
                        rows={secretEnvRows}
                        secret
                        showSecrets={showSecrets}
                        disabled={secretsDisabled}
                        locked={secretsDisabled}
                        keyPlaceholder="API_TOKEN"
                        valuePlaceholder={secretsDisabled ? t('hooks.unlockToEditSecrets') : t('hooks.kvSecretValuePlaceholder')}
                        emptyHint={secretsDisabled ? t('hooks.unlockToEditSecrets') : t('hooks.kvEmptySecretEnv')}
                        addLabel={t('hooks.kvAddSecretEnv')}
                        deleteLabel={t('common.delete')}
                        onChange={rows => { setSecretEnvRows(rows); setSecretsTouched(true); setIsDirty(true) }}
                      />

                      {draft.handler.type === 'http' && (
                        <HookKVEditor
                          title={t('hooks.fieldSecretHeaders')}
                          rows={secretHeaderRows}
                          secret
                          showSecrets={showSecrets}
                          disabled={secretsDisabled}
                          locked={secretsDisabled}
                          keyPlaceholder="Authorization"
                          valuePlaceholder={secretsDisabled ? t('hooks.unlockToEditSecrets') : t('hooks.kvSecretValuePlaceholder')}
                          emptyHint={secretsDisabled ? t('hooks.unlockToEditSecrets') : t('hooks.kvEmptySecretHeaders')}
                          addLabel={t('hooks.kvAddSecretHeader')}
                          deleteLabel={t('common.delete')}
                          onChange={rows => { setSecretHeaderRows(rows); setSecretsTouched(true); setIsDirty(true) }}
                        />
                      )}
                    </div>
                  </div>

                  {/* Per-Agent Overrides */}
                  <div className="card-base p-4 space-y-3">
                    <button
                      type="button"
                      className="flex items-center gap-1.5 text-xs font-semibold cursor-pointer"
                      style={{ color: 'var(--text-primary)' }}
                      onClick={() => setShowOverrides(v => !v)}
                    >
                      {showOverrides ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                      <span>{t('hooks.overridesTitle')} ({overrideKeys.length})</span>
                    </button>

                    {showOverrides && (
                      <div className="space-y-3">
                        <div className="flex items-center gap-2">
                          <select
                            value={newOverrideAgent}
                            onChange={e => setNewOverrideAgent(e.target.value)}
                            className="input-base font-mono text-xs"
                          >
                            {OVERRIDE_AGENT_KINDS.map(k => <option key={k} value={k}>{k}</option>)}
                          </select>
                          <GlassButton
                            size="sm"
                            icon={<Plus />}
                            onClick={() => {
                              if (!draft.agentOverrides?.[newOverrideAgent]) {
                                updateOverride(newOverrideAgent, { command: '' })
                              }
                            }}
                          >
                            {t('hooks.overridesAdd')}
                          </GlassButton>
                        </div>

                        {overrideKeys.length === 0 ? (
                          <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('hooks.overridesEmpty')}</p>
                        ) : (
                          overrideKeys.map(agentKey => {
                            const ov = draft.agentOverrides?.[agentKey] ?? {}
                            const enabledVal = ov.enabled === undefined ? 'inherit' : (ov.enabled ? 'true' : 'false')
                            return (
                              <div key={agentKey} className="rounded-lg p-3 space-y-2" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}>
                                <div className="flex items-center justify-between gap-2">
                                  <span className="text-xs font-mono font-semibold" style={{ color: 'var(--accent-primary)' }}>{agentKey}</span>
                                  <button
                                    type="button"
                                    className="text-xs cursor-pointer"
                                    style={{ color: 'var(--color-error)' }}
                                    onClick={() => removeOverride(agentKey)}
                                  >
                                    {t('hooks.overridesRemove')}
                                  </button>
                                </div>
                                <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                                  <select
                                    value={enabledVal}
                                    onChange={e => {
                                      const v = e.target.value
                                      updateOverride(agentKey, { enabled: v === 'inherit' ? undefined : v === 'true' })
                                    }}
                                    className="input-base text-xs"
                                  >
                                    <option value="inherit">{t('hooks.overridesEnabledInherit')}</option>
                                    <option value="true">{t('hooks.overridesEnabledTrue')}</option>
                                    <option value="false">{t('hooks.overridesEnabledFalse')}</option>
                                  </select>
                                  <select
                                    value={ov.event ?? ''}
                                    onChange={e => updateOverride(agentKey, { event: (e.target.value || undefined) as HookEvent | undefined })}
                                    className="input-base text-xs font-mono"
                                  >
                                    <option value="">{t('hooks.overridesEventInherit')}</option>
                                    {HOOK_EVENTS.map(ev => <option key={ev} value={ev}>{ev}</option>)}
                                  </select>
                                  <input
                                    value={ov.matcher?.pattern ?? ''}
                                    onChange={e => updateOverride(agentKey, { matcher: { ...(ov.matcher ?? {}), pattern: e.target.value } })}
                                    placeholder={t('hooks.overridesMatcherPlaceholder')}
                                    className="input-base text-xs font-mono"
                                  />
                                  <input
                                    value={ov.command ?? ''}
                                    onChange={e => updateOverride(agentKey, { command: e.target.value })}
                                    placeholder={t('hooks.overridesCommandPlaceholder')}
                                    className="input-base text-xs font-mono"
                                  />
                                </div>
                              </div>
                            )
                          })
                        )}
                      </div>
                    )}
                  </div>

                  {/* Bundle Scripts */}
                  {!isCreating && selectedHookID && (
                    <div className="card-base p-4 space-y-3">
                      <div className="flex items-center justify-between gap-2 flex-wrap">
                        <div>
                          <h3 className="text-xs font-semibold flex items-center gap-1.5" style={{ color: 'var(--text-primary)' }}>
                            <FileCode2 size={14} /> {t('hooks.scriptsTitle')}
                          </h3>
                          {isWeb && (
                            <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>{t('hooks.webPathHint')}</p>
                          )}
                        </div>
                        <div className="flex items-center gap-2">
                          <input
                            ref={fileUploadRef}
                            type="file"
                            className="hidden"
                            onChange={e => {
                              const file = e.target.files?.[0]
                              if (file) void handleUploadScript(file)
                              e.target.value = ''
                            }}
                          />
                          <GlassButton size="sm" icon={<Plus />} disabled={scriptBusy || detailLoading || detail?.hook.id !== selectedHookID} onClick={() => setShowNewScript(v => !v)}>
                            {t('hooks.newScript')}
                          </GlassButton>
                          <GlassButton size="sm" icon={<Upload />} disabled={scriptBusy || detailLoading || detail?.hook.id !== selectedHookID} onClick={() => fileUploadRef.current?.click()}>
                            {t('hooks.uploadScript')}
                          </GlassButton>
                          <GlassButton size="sm" icon={isWeb ? <Copy /> : <FolderOpen />} onClick={() => void handleOpenHookDir()}>
                            {isWeb ? t('hooks.copyServerPath') : t('hooks.openDir')}
                          </GlassButton>
                        </div>
                      </div>

                      {showNewScript && (
                        <div className="flex items-center gap-2">
                          <input
                            value={newScriptName}
                            onChange={e => setNewScriptName(e.target.value)}
                            placeholder="check.sh"
                            className="input-base flex-1 font-mono text-xs"
                          />
                          <GlassButton size="sm" disabled={scriptBusy} onClick={() => void handleCreateScript()}>
                            {t('hooks.createScriptBtn')}
                          </GlassButton>
                        </div>
                      )}

                      <div className="flex gap-2 flex-wrap">
                        {(detail?.scripts ?? []).map(sc => (
                          <div
                            key={sc}
                            className="inline-flex items-center rounded text-xs font-mono"
                            style={{
                              background: activeScriptName === sc ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                              border: `1px solid ${activeScriptName === sc ? 'var(--border-accent)' : 'var(--border-base)'}`,
                            }}
                          >
                            <button
                              type="button"
                              className="px-2 py-1 cursor-pointer"
                              onClick={() => void handleSelectScript(sc)}
                            >
                              {sc}
                            </button>
                            <button
                              type="button"
                              className="pr-2 py-1 opacity-60 hover:opacity-100 cursor-pointer"
                              disabled={scriptBusy}
                              aria-label={`${t('hooks.deleteScriptTitle')} ${sc}`}
                              title={t('hooks.deleteScriptTitle')}
                              onClick={() => setPendingDeleteScript(sc)}
                            >
                              <Trash2 size={11} />
                            </button>
                          </div>
                        ))}
                      </div>

                      {activeScriptName && (
                        <div className="space-y-2">
                          <textarea
                            rows={8}
                            value={scriptContent}
                            disabled={scriptLoading || detailLoading || detail?.hook.id !== selectedHookID}
                            onChange={e => { setScriptContent(e.target.value); setIsScriptDirty(true) }}
                            className="input-base w-full font-mono text-xs"
                          />
                          <div className="flex justify-end">
                            <GlassButton size="sm" icon={<Save />} disabled={scriptBusy || scriptLoading || detailLoading || detail?.hook.id !== selectedHookID} onClick={() => void handleSaveScript()}>
                              {t('hooks.saveScriptBtn', { name: activeScriptName })}
                            </GlassButton>
                          </div>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              )
            )}

            {detailTab === 'targets' && (
              <div className="max-w-5xl space-y-5">
                {selectedHookID && selectedHookSummary && (
                  <div
                    className="rounded-lg px-4 py-3 flex items-center justify-between gap-3 flex-wrap text-xs"
                    style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)' }}
                  >
                    <div className="flex items-center gap-2 flex-wrap min-w-0">
                      <span style={{ color: 'var(--text-muted)' }}>{t('hooks.activeTargetHookLabel')}</span>
                      <span className="font-semibold truncate" style={{ color: 'var(--text-primary)' }}>
                        {selectedHookSummary.name}
                      </span>
                      <span className="px-1.5 py-0.5 rounded font-mono text-[10px]" style={{ background: 'var(--bg-surface)', color: 'var(--accent-primary)' }}>
                        {selectedHookSummary.id}
                      </span>
                    </div>
                    {!selectedHookSummary.enabled && (
                      <span className="inline-flex items-center gap-1 text-[11px]" style={{ color: 'var(--color-warning)' }}>
                        <AlertTriangle size={12} /> {t('hooks.hookDisabledPushHint')}
                      </span>
                    )}
                  </div>
                )}

                {groupedTargets.length === 0 ? (
                  <div className="text-sm py-8 text-center" style={{ color: 'var(--text-muted)' }}>
                    {t('hooks.targetsEmpty')}
                  </div>
                ) : groupedTargets.map(group => (
                  <div key={group.hostId} className="card-base p-4 space-y-3">
                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      <h3 className="text-xs font-semibold uppercase tracking-wide" style={{ color: 'var(--text-secondary)' }}>
                        {group.hostName} {!group.isLocal && `(${group.hostState})`}
                      </h3>
                      {!group.isLocal && (
                        <span className="text-[11px]" style={{ color: 'var(--color-warning)' }}>
                          {t('hooks.remoteSecretNotice')}
                        </span>
                      )}
                    </div>

                    <div className="space-y-2.5">
                      {group.items.map(tg => {
                        const pushedHookIds = tg.pushedHookIds ?? []
                        const isPushedForHook = Boolean(
                          selectedHookID && (
                            pushedHookIds.includes(selectedHookID) ||
                            selectedHookSummary?.pushedAgents?.includes(tg.agentName)
                          ),
                        )
                        const isAssignedForHook = Boolean(selectedHookID && (tg.selectedHookIds ?? []).includes(selectedHookID))
                        const isActiveOnAgent = isPushedForHook || isAssignedForHook
                        const needsUpdate = isPushedForHook && tg.status === 'pendingPush'
                        const pendingConflict = pushConflictsByAgent[tg.agentName]
                        const conflictRes = pendingConflict?.res
                        const isBusy = Boolean(busyTargets[tg.agentName]) || pushingAgent === tg.agentName
                        return (
                          <div
                            key={tg.agentName}
                            className="rounded-lg p-3 space-y-2.5"
                            style={{
                              background: 'var(--bg-elevated)',
                              border: `1px solid ${isPushedForHook ? 'var(--border-accent)' : 'var(--border-base)'}`,
                              opacity: tg.supportsHooks ? 1 : 0.7,
                            }}
                          >
                            <div className="flex items-center justify-between gap-3 flex-wrap">
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center gap-2 flex-wrap">
                                  <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{tg.displayName}</span>
                                  <span className="px-1.5 py-0.5 rounded text-[10px] font-mono uppercase" style={{
                                    background: tg.maturity === 'verified' ? 'rgba(64,181,138,0.14)' : tg.maturity === 'experimental' ? 'rgba(245,158,11,0.14)' : 'var(--bg-surface)',
                                    color: tg.maturity === 'verified' ? 'var(--color-success)' : tg.maturity === 'experimental' ? 'var(--color-warning)' : 'var(--text-muted)',
                                  }}>
                                    {tg.maturity}
                                  </span>
                                  {selectedHookID && tg.supportsHooks && (
                                    <span
                                      className="px-1.5 py-0.5 rounded text-[10px] font-medium"
                                      style={isPushedForHook ? (
                                        needsUpdate
                                          ? { background: 'rgba(245,158,11,0.16)', color: 'var(--color-warning)' }
                                          : { background: 'rgba(64,181,138,0.16)', color: 'var(--color-success)' }
                                      ) : isAssignedForHook ? {
                                        background: 'rgba(245,158,11,0.14)', color: 'var(--color-warning)',
                                      } : {
                                        background: 'var(--bg-surface)', color: 'var(--text-muted)',
                                      }}
                                    >
                                      {isPushedForHook
                                        ? (needsUpdate ? t('hooks.hookStateUpdatePending') : t('hooks.hookStatePushed'))
                                        : isAssignedForHook
                                          ? t('hooks.hookStatePendingPush')
                                          : t('hooks.hookStateNotPushed')}
                                    </span>
                                  )}
                                  <span className="px-1.5 py-0.5 rounded text-[10px] font-mono" style={{ background: 'var(--bg-surface)', color: 'var(--text-secondary)' }}>
                                    {t('hooks.targetManagedBadge', { count: tg.managedCount })}
                                  </span>
                                </div>
                                <p className="text-[11px] font-mono truncate mt-0.5" style={{ color: 'var(--text-muted)' }}>
                                  {tg.hooksConfigPath || t('hooks.targetUnsupportedPath')}
                                </p>
                                {tg.supportsHooks ? (
                                  <p className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                                    {t('hooks.blockingSemanticsLabel', { semantics: tg.blockingSemantics })}
                                  </p>
                                ) : (
                                  <p className="inline-flex items-center gap-1 text-[11px] mt-0.5" style={{ color: 'var(--color-warning)' }}>
                                    <ShieldOff size={11} /> {t('hooks.noBlockingProtection')}
                                  </p>
                                )}
                              </div>

                              {tg.supportsHooks && (
                                <div className="flex items-center gap-2.5 flex-wrap">
                                  <label className="inline-flex items-center gap-1 text-xs cursor-pointer">
                                    <input
                                      type="checkbox"
                                      disabled={isBusy}
                                      checked={tg.autoPush}
                                      onChange={e => void handleUpdateTargetFlags(tg, e.target.checked, tg.allowSecretPush)}
                                    />
                                    <span>{t('hooks.autoPush')}</span>
                                  </label>
                                  <label className="inline-flex items-center gap-1 text-xs cursor-pointer">
                                    <input
                                      type="checkbox"
                                      disabled={isBusy}
                                      checked={tg.allowSecretPush}
                                      onChange={e => void handleUpdateTargetFlags(tg, tg.autoPush, e.target.checked)}
                                    />
                                    <span>{t('hooks.allowSecrets')}</span>
                                  </label>
                                  <GlassButton size="sm" icon={<Eye />} onClick={() => void handlePreviewTarget(tg.agentName)}>
                                    {t('hooks.previewNative')}
                                  </GlassButton>
                                  {selectedHookID ? (
                                    <>
                                      {isActiveOnAgent && (
                                        <GlassButton
                                          size="sm"
                                          icon={<Trash2 />}
                                          disabled={isBusy}
                                          className="text-[var(--color-error)]"
                                          onClick={() => void handleRemoveHookFromTarget(selectedHookID, tg.agentName, false)}
                                        >
                                          {t('hooks.removeFromAgent')}
                                        </GlassButton>
                                      )}
                                      <GlassButton
                                        size="sm"
                                        material="tinted"
                                        className="bg-[var(--btn-primary-bg)] text-white"
                                        icon={<Send />}
                                        disabled={isBusy || (selectedHookSummary !== null && !selectedHookSummary.enabled)}
                                        onClick={() => void handlePushHookToTarget(selectedHookID, tg.agentName, false)}
                                      >
                                        {isPushedForHook
                                          ? (needsUpdate ? t('hooks.updatePush') : t('hooks.repushNow'))
                                          : t('hooks.pushNow')}
                                      </GlassButton>
                                    </>
                                  ) : (
                                    <GlassButton
                                      size="sm"
                                      material="tinted"
                                      className="bg-[var(--btn-primary-bg)] text-white"
                                      icon={<Send />}
                                      disabled={isBusy}
                                      onClick={() => void handlePushTarget(tg.agentName, false)}
                                    >
                                      {t('hooks.pushNow')}
                                    </GlassButton>
                                  )}
                                </div>
                              )}
                            </div>

                            {tg.supportsHooks && pushedHookIds.length > 0 && (
                              <div className="flex items-center gap-1.5 flex-wrap pt-1" style={{ borderTop: '1px solid var(--border-base)' }}>
                                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                                  {t('hooks.pushedHooksOnAgentLabel')}
                                </span>
                                {pushedHookIds.map(hid => {
                                  const label = hookNameById.get(hid) ?? hid
                                  const isCurrent = hid === selectedHookID
                                  return (
                                    <span
                                      key={hid}
                                      className="inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px]"
                                      style={{
                                        background: isCurrent ? 'var(--accent-glow)' : 'var(--bg-surface)',
                                        border: `1px solid ${isCurrent ? 'var(--border-accent)' : 'var(--border-base)'}`,
                                        color: isCurrent ? 'var(--accent-primary)' : 'var(--text-secondary)',
                                      }}
                                    >
                                      <button
                                        type="button"
                                        className="cursor-pointer hover:underline"
                                        onClick={() => selectHook(hid)}
                                      >
                                        {label}
                                      </button>
                                      <button
                                        type="button"
                                        disabled={isBusy}
                                        className="opacity-65 hover:opacity-100 cursor-pointer"
                                        title={t('hooks.removeSpecificHookTitle', { hook: label, agent: tg.displayName })}
                                        aria-label={t('hooks.removeSpecificHookTitle', { hook: label, agent: tg.displayName })}
                                        onClick={() => void handleRemoveHookFromTarget(hid, tg.agentName, false)}
                                      >
                                        <X size={11} />
                                      </button>
                                    </span>
                                  )
                                })}
                              </div>
                            )}

                            {tg.lastError && (
                              <div className="rounded px-2.5 py-1.5 text-xs break-all" style={{ background: 'rgba(248,113,113,0.1)', color: 'var(--color-error)' }}>
                                {tg.lastError}
                              </div>
                            )}

                            {tg.warnings && tg.warnings.length > 0 && (
                              <div className="space-y-1 pt-1">
                                {tg.warnings.map((w, idx) => (
                                  <div
                                    key={`${w.code}-${idx}`}
                                    className="flex items-start gap-1.5 rounded px-2 py-1 text-[11px]"
                                    style={{ background: 'rgba(245,158,11,0.12)', color: 'var(--color-warning)' }}
                                  >
                                    <AlertTriangle size={12} className="shrink-0 mt-0.5" />
                                    <span>
                                      <strong className="font-mono">{w.code}</strong>
                                      {w.hookName ? ` (${w.hookName})` : ''}: {w.message}
                                    </span>
                                  </div>
                                ))}
                              </div>
                            )}

                            {conflictRes && conflictRes.conflicts && conflictRes.conflicts.length > 0 && (
                              <div className="rounded p-2.5 space-y-2 text-xs" style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)' }}>
                                <p className="font-medium" style={{ color: 'var(--color-error)' }}>
                                  {t('hooks.driftConflictTitle', { count: conflictRes.conflicts.length })}
                                </p>
                                {conflictRes.conflicts.map((c, i) => (
                                  <div key={i} className="font-mono text-[11px]">
                                    [{c.nativeEvent}] {c.hookName}: {c.existingSummary}
                                  </div>
                                ))}
                                <GlassButton
                                  size="sm"
                                  disabled={isBusy}
                                  onClick={() => {
                                    if (pendingConflict?.action === 'push-hook' && pendingConflict.hookId) {
                                      void handlePushHookToTarget(pendingConflict.hookId, tg.agentName, true)
                                    } else if (pendingConflict?.action === 'remove-hook' && pendingConflict.hookId) {
                                      void handleRemoveHookFromTarget(pendingConflict.hookId, tg.agentName, true)
                                    } else {
                                      void handlePushTarget(tg.agentName, true)
                                    }
                                  }}
                                >
                                  {t('hooks.forceOverwrite')}
                                </GlassButton>
                              </div>
                            )}
                          </div>
                        )
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )}

            {detailTab === 'dryrun' && (
              !selectedHookID ? (
                <div className="text-sm" style={{ color: 'var(--text-muted)' }}>{t('hooks.empty')}</div>
              ) : (
                <div className="max-w-4xl space-y-4">
                  <div className="rounded-lg p-3 text-xs flex items-start gap-2" style={{ background: 'var(--bg-elevated)', color: 'var(--text-secondary)' }}>
                    <Terminal size={14} className="shrink-0 mt-0.5" />
                    <span>{t('hooks.dryRunNotice')}</span>
                  </div>

                  {(isDirty || isScriptDirty) && (
                    <div className="rounded-lg p-2.5 text-xs flex items-center gap-2" style={{ background: 'rgba(245,158,11,0.12)', color: 'var(--color-warning)' }}>
                      <AlertTriangle size={14} />
                      <span>{t('hooks.dryRunUnsavedHint')}</span>
                    </div>
                  )}

                  <label className="block space-y-1">
                    <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>{t('hooks.dryRunStdinLabel')}</span>
                    <textarea
                      rows={6}
                      value={dryRunStdin}
                      onChange={e => setDryRunStdin(e.target.value)}
                      className="input-base w-full font-mono text-xs"
                    />
                  </label>

                  <div className="flex items-center justify-between gap-3 flex-wrap">
                    {draft.handler.type === 'http' ? (
                      <label className="inline-flex items-center gap-2 text-xs cursor-pointer">
                        <input
                          type="checkbox"
                          checked={dryRunExecHTTP}
                          onChange={e => setDryRunExecHTTP(e.target.checked)}
                        />
                        <span>{t('hooks.executeHttp')}</span>
                      </label>
                    ) : <div />}

                    <GlassButton
                      size="sm"
                      material="tinted"
                      className="bg-[var(--btn-primary-bg)] text-white"
                      icon={<Play />}
                      disabled={dryRunning}
                      onClick={() => void handleRunDryRun()}
                    >
                      {t('hooks.runDryRun')}
                    </GlassButton>
                  </div>

                  {dryRunResult && (
                    <div className="card-base p-4 space-y-3">
                      <div className="flex items-center gap-2 flex-wrap text-xs">
                        <span
                          className="px-2 py-0.5 rounded font-semibold"
                          style={{
                            background: dryRunResult.blocked ? 'rgba(248,113,113,0.16)' : 'rgba(64,181,138,0.16)',
                            color: dryRunResult.blocked ? 'var(--color-error)' : 'var(--color-success)',
                          }}
                        >
                          {dryRunResult.blocked ? t('hooks.blockedBadge') : t('hooks.allowedBadge')}
                        </span>
                        {dryRunResult.simulated && (
                          <span className="px-2 py-0.5 rounded font-mono" style={{ background: 'rgba(245,158,11,0.15)', color: 'var(--color-warning)' }}>
                            {t('hooks.simulatedBadge')}
                          </span>
                        )}
                        {dryRunResult.httpStatus ? (
                          <span className="font-mono" style={{ color: 'var(--text-secondary)' }}>HTTP {dryRunResult.httpStatus}</span>
                        ) : null}
                        <span className="font-mono" style={{ color: 'var(--text-secondary)' }}>exit={dryRunResult.exitCode}</span>
                        <span className="font-mono" style={{ color: 'var(--text-muted)' }}>{dryRunResult.durationMs}ms</span>
                        {(dryRunResult.maskedSecretsCount ?? 0) > 0 && (
                          <span className="font-mono" style={{ color: 'var(--color-warning)' }}>
                            {t('hooks.dryRunRedactedCount', { count: dryRunResult.maskedSecretsCount ?? 0 })}
                          </span>
                        )}
                      </div>
                      {dryRunResult.notes && (
                        <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{dryRunResult.notes}</p>
                      )}
                      {dryRunResult.stdout && (
                        <div>
                          <p className="text-[11px] mb-1" style={{ color: 'var(--text-muted)' }}>stdout</p>
                          <pre className="rounded p-2.5 text-xs font-mono overflow-x-auto" style={{ background: 'var(--bg-surface)' }}>
                            {dryRunResult.stdout}
                          </pre>
                        </div>
                      )}
                      {dryRunResult.stderr && (
                        <div>
                          <p className="text-[11px] mb-1" style={{ color: 'var(--color-error)' }}>stderr</p>
                          <pre className="rounded p-2.5 text-xs font-mono overflow-x-auto" style={{ background: 'var(--bg-surface)', color: 'var(--color-error)' }}>
                            {dryRunResult.stderr}
                          </pre>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              )
            )}
          </div>
        </div>
      </div>

      {/* Inline Vault Unlock / Init Dialog */}
      <VaultDialog
        open={vaultDialogOpen}
        mode={vaultDialogMode}
        onOpenChange={setVaultDialogOpen}
        onStatusChange={(nextStatus) => {
          setVaultStatus(nextStatus)
          void loadAll()
          if (selectedHookID && !isCreating) {
            void loadHookDetail(selectedHookID)
          }
        }}
      />

      {/* Built-in Presets Dialog */}
      <GlassDialog open={showPresetsDialog} onOpenChange={setShowPresetsDialog}>
        <GlassDialogContent className="w-[min(38rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.presetsTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('hooks.presetsDesc')}</GlassDialogDescription>
          <div className="space-y-2.5 max-h-96 overflow-y-auto">
            {presets.map(p => (
              <div key={p.id} className="rounded-lg p-3 flex items-center justify-between gap-3" style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}>
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{p.name}</span>
                    <span className="px-1.5 py-0.5 rounded text-[10px] font-mono" style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}>
                      {p.category}
                    </span>
                    {p.securityBlocking && (
                      <span className="px-1.5 py-0.5 rounded text-[10px]" style={{ background: 'rgba(248,113,113,0.14)', color: 'var(--color-error)' }}>
                        {t('hooks.blockingPresetBadge')}
                      </span>
                    )}
                  </div>
                  <p className="text-xs mt-1" style={{ color: 'var(--text-secondary)' }}>{p.description}</p>
                </div>
                <GlassButton size="sm" disabled={importingPresetID !== null} onClick={() => void handleImportPreset(p, false)}>
                  {t('hooks.importPreset')}
                </GlassButton>
              </div>
            ))}
          </div>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.close')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Confirm Overwrite Existing Preset Dialog */}
      <GlassDialog open={pendingOverwritePreset !== null} onOpenChange={(open) => { if (!open) setPendingOverwritePreset(null) }}>
        <GlassDialogContent className="w-[min(28rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.presetOverwriteTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {t('hooks.presetOverwriteDesc', { name: pendingOverwritePreset?.name ?? '' })}
          </GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.cancel')}</GlassDialogClose>
            <GlassButton
              size="sm"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              disabled={importingPresetID !== null}
              onClick={() => { if (pendingOverwritePreset) void handleImportPreset(pendingOverwritePreset, true) }}
            >
              {t('hooks.presetOverwriteConfirm')}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Adopt Dialog */}
      <GlassDialog open={showAdoptDialog} onOpenChange={setShowAdoptDialog}>
        <GlassDialogContent className="w-[min(42rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.adoptTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('hooks.adoptDesc')}</GlassDialogDescription>
          <div className="space-y-2 max-h-80 overflow-y-auto">
            {scanning ? (
              <p className="text-xs py-6 text-center" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
            ) : adoptScanError ? (
              <p className="text-xs py-4 text-center" style={{ color: 'var(--color-error)' }}>
                {t('hooks.adoptScanFailed', { error: adoptScanError })}
              </p>
            ) : scannedHooks.length === 0 ? (
              <p className="text-xs py-6 text-center" style={{ color: 'var(--text-muted)' }}>{t('hooks.adoptEmpty')}</p>
            ) : (
              scannedHooks.map(item => {
                const key = `${item.agentName}::${item.signature}`
                const checked = adoptSelected.has(key)
                return (
                  <label
                    key={key}
                    className="flex items-start gap-2.5 rounded-lg p-2.5 cursor-pointer"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => {
                        setAdoptSelected(prev => {
                          const next = new Set(prev)
                          if (next.has(key)) next.delete(key)
                          else next.add(key)
                          return next
                        })
                      }}
                    />
                    <div className="min-w-0 flex-1 text-xs">
                      <div className="flex items-center gap-2 font-mono">
                        <span style={{ color: 'var(--accent-primary)' }}>{item.agentName}</span>
                        <span>{item.nativeEvent}</span>
                        {item.matcher && <span style={{ color: 'var(--text-muted)' }}>[{item.matcher}]</span>}
                      </div>
                      <p className="font-mono truncate mt-0.5" style={{ color: 'var(--text-secondary)' }}>
                        {item.command || item.url || item.prompt}
                      </p>
                    </div>
                  </label>
                )
              })
            )}
          </div>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.cancel')}</GlassDialogClose>
            <GlassButton
              size="sm"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              disabled={adoptSelected.size === 0 || adopting}
              onClick={() => void handleAdoptConfirm()}
            >
              {t('hooks.adoptSelected', { count: adoptSelected.size })}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete Hook Confirm Dialog */}
      <GlassDialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <GlassDialogContent className="w-[min(28rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.deleteConfirm', { name: draft.name || selectedHookID || '' })}</GlassDialogTitle>
          <label className="flex items-center gap-2 text-xs cursor-pointer py-2">
            <input
              type="checkbox"
              checked={deleteRemoveFromAgents}
              onChange={e => setDeleteRemoveFromAgents(e.target.checked)}
            />
            <span>{t('hooks.removeFromAgents')}</span>
          </label>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.cancel')}</GlassDialogClose>
            <GlassButton size="sm" disabled={deleting} onClick={() => void handleDeleteHook()}>{t('hooks.delete')}</GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete Script Confirm Dialog */}
      <GlassDialog open={pendingDeleteScript !== null} onOpenChange={open => { if (!open) setPendingDeleteScript(null) }}>
        <GlassDialogContent className="w-[min(26rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.deleteScriptConfirm', { name: pendingDeleteScript ?? '' })}</GlassDialogTitle>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.cancel')}</GlassDialogClose>
            <GlassButton
              size="sm"
              disabled={scriptBusy}
              onClick={() => { if (pendingDeleteScript) void handleDeleteScript(pendingDeleteScript) }}
            >
              {t('hooks.delete')}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Unsaved Changes Confirm Dialog */}
      <GlassDialog open={pendingAction !== null} onOpenChange={open => { if (!open) setPendingAction(null) }}>
        <GlassDialogContent className="w-[min(26rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.unsavedConfirmTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('hooks.unsavedConfirmDesc')}</GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.cancel')}</GlassDialogClose>
            <GlassButton
              size="sm"
              onClick={() => {
                const fn = pendingAction
                setPendingAction(null)
                setIsDirty(false)
                setIsScriptDirty(false)
                fn?.()
              }}
            >
              {t('hooks.discardChanges')}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Native Agent Preview Dialog */}
      <GlassDialog open={previewTarget !== null} onOpenChange={open => { if (!open) setPreviewTarget(null) }}>
        <GlassDialogContent className="w-[min(42rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('hooks.previewTitle', { agent: previewTarget?.agentName ?? '' })}</GlassDialogTitle>
          <GlassDialogDescription className="font-mono text-xs break-all">
            {previewTarget?.hooksConfigPath}
          </GlassDialogDescription>
          <div className="space-y-2 max-h-80 overflow-y-auto">
            {previewTarget?.parseError && (
              <p className="text-xs" style={{ color: 'var(--color-error)' }}>{previewTarget.parseError}</p>
            )}
            {(previewTarget?.hooks ?? []).length === 0 ? (
              <p className="text-xs py-4 text-center" style={{ color: 'var(--text-muted)' }}>{t('hooks.previewEmpty')}</p>
            ) : (
              previewTarget?.hooks.map((h, i) => (
                <div key={`${h.signature}-${i}`} className="rounded p-2.5 text-xs space-y-1" style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}>
                  <div className="flex items-center gap-2 font-mono">
                    <span style={{ color: 'var(--accent-primary)' }}>{h.nativeEvent}</span>
                    {h.matcher && <span style={{ color: 'var(--text-muted)' }}>[{h.matcher}]</span>}
                    <span className="ml-auto inline-flex items-center gap-1 text-[10px]" style={{ color: h.isManaged ? 'var(--color-success)' : 'var(--text-muted)' }}>
                      {h.isManaged ? <><CheckCircle2 size={11} /> {t('hooks.previewManaged', { id: h.managedHookId ?? '' })}</> : t('hooks.previewUnmanaged')}
                    </span>
                    {h.isManaged && h.managedHookId && previewTarget && (
                      <button
                        type="button"
                        disabled={previewBusyHookId !== null || pushingAgent !== null}
                        onClick={() => void handleRemoveHookFromTarget(h.managedHookId!, previewTarget.agentName, false, { refreshPreview: true })}
                        className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] cursor-pointer disabled:opacity-50"
                        style={{ background: 'rgba(248,113,113,0.12)', color: 'var(--color-error)' }}
                        title={t('hooks.removeFromAgent')}
                      >
                        <Trash2 size={11} />
                        <span>{t('hooks.removeFromAgent')}</span>
                      </button>
                    )}
                  </div>
                  <p className="font-mono break-all" style={{ color: 'var(--text-secondary)' }}>{h.command || h.url || h.prompt}</p>
                </div>
              ))
            )}
          </div>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.close')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

function HookKVEditor({
  title,
  rows,
  secret = false,
  showSecrets = false,
  disabled = false,
  locked = false,
  keyPlaceholder,
  valuePlaceholder,
  emptyHint,
  addLabel,
  deleteLabel,
  onChange,
}: {
  title: string
  rows: HookKVRow[]
  secret?: boolean
  showSecrets?: boolean
  disabled?: boolean
  locked?: boolean
  keyPlaceholder: string
  valuePlaceholder: string
  emptyHint: string
  addLabel: string
  deleteLabel: string
  onChange: (rows: HookKVRow[]) => void
}) {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <span className="text-xs font-medium flex items-center gap-1.5" style={{ color: 'var(--text-secondary)' }}>
          {secret && <Lock size={11} />}
          <span>{title}</span>
          {rows.length > 0 && (
            <span className="text-[10px] font-mono px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-surface)', color: 'var(--text-muted)' }}>
              {rows.length}
            </span>
          )}
        </span>
        <GlassButton
          size="sm"
          icon={<Plus />}
          disabled={disabled}
          onClick={() => onChange([...rows, createKVRow('', '', false)])}
        >
          {addLabel}
        </GlassButton>
      </div>

      {rows.length === 0 ? (
        <div
          className="rounded-lg px-3 py-2 text-xs"
          style={{ background: 'var(--bg-surface)', border: '1px dashed var(--border-base)', color: 'var(--text-muted)' }}
        >
          {emptyHint}
        </div>
      ) : (
        <div
          className="grid grid-cols-1 sm:grid-cols-[var(--hook-kv-key-col)_minmax(0,1fr)_auto] gap-2 items-center"
          style={{
            '--hook-kv-key-col': `${Math.min(36, Math.max(16, ...rows.map(r => (r.key || keyPlaceholder).length + 4)))}ch`,
          } as any}
        >
          {rows.map(row => (
            <div key={row.id} className="contents">
              {row.keyLocked ? (
                <input
                  type="text"
                  readOnly
                  value={row.key}
                  title={row.key}
                  aria-label={row.key}
                  className="input-base w-full font-mono text-xs select-all cursor-default"
                  style={{ background: 'var(--bg-surface)', color: 'var(--text-secondary)' }}
                />
              ) : (
                <input
                  type="text"
                  value={row.key}
                  disabled={disabled}
                  placeholder={keyPlaceholder}
                  onChange={e => onChange(rows.map(r => (r.id === row.id ? { ...r, key: e.target.value } : r)))}
                  className="input-base w-full font-mono text-xs"
                />
              )}
              <input
                type={secret && !showSecrets ? 'password' : 'text'}
                value={locked ? '' : row.value}
                disabled={disabled}
                placeholder={locked ? '••••••••' : valuePlaceholder}
                onChange={e => onChange(rows.map(r => (r.id === row.id ? { ...r, value: e.target.value } : r)))}
                className="input-base w-full min-w-0 font-mono text-xs"
              />
              <button
                type="button"
                disabled={disabled}
                title={deleteLabel}
                aria-label={`${deleteLabel} ${row.key || keyPlaceholder}`}
                onClick={() => onChange(rows.filter(r => r.id !== row.id))}
                className="p-1.5 rounded-lg justify-self-end sm:justify-self-center cursor-pointer disabled:opacity-40"
                style={{ color: 'var(--text-muted)' }}
              >
                <Trash2 size={13} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

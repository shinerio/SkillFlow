import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  AlertTriangle,
  BookOpen,
  Brain,
  Check,
  Copy,
  Download,
  FileCode2,
  FolderOpen,
  Layers,
  Lock,
  Plus,
  RefreshCw,
  Save,
  ScanSearch,
  Server,
  Shield,
  Trash2,
  UserRoundCog,
} from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { toast } from '@/components/liquid-glass/glass-toast'
import { VaultDialog, type VaultDialogMode } from '../components/VaultDialog'
import { resolveVaultPromptMode } from '../lib/vaultErrors'
import { useLanguage } from '../contexts/LanguageContext'
import {
  AddLibrarySkillsToPersona,
  AdoptPersona,
  AdoptPersonaOnHost,
  BindPersonaToHost,
  BindRestoredPersona,
  DeletePersona,
  DeletePersonaFile,
  DiscoverPersonas,
  DiscoverPersonasOnHost,
  GetPersonaDefaultRestorePath,
  GetPersonaDetail,
  GetPersonaDetailOnHost,
  GetVaultStatus,
  ListPersonas,
  ListRemoteHosts,
  ListSkills,
  ReadPersonaFile,
  RemovePersonaSkill,
  ResolvePersonaConflict,
  ResolvePersonaConflictOnHost,
  SavePersonaFile,
  SetPersonaAutoSync,
  SyncAllPersonas,
  SyncPersona,
  SyncPersonaOnHost,
  UnbindPersonaFromHost,
  type DiscoveredPersona,
  type PersonaConflictView,
  type PersonaDetail,
  type PersonaPlatform,
  type PersonaSummary,
  type PersonaSyncReport,
  type VaultStatus,
} from '../lib/backend'
import { LOCAL_HOST_ID, type RemoteHostSummary } from '../lib/remoteHosts'
import { copyTextToClipboard } from '../lib/clipboard'
import { register, shell } from '../lib/shell'
import { subscribeToEvents } from '../lib/wailsEvents'

type DetailTab = 'core' | 'memory' | 'skills' | 'secret' | 'conflicts'

const PLATFORMS: Array<'all' | PersonaPlatform> = ['all', 'orca', 'openclaw', 'hermes', 'custom']

let cachedPersonas: PersonaSummary[] | null = null

export default function Personas() {
  const { t } = useLanguage()
  const navigate = useNavigate()

  const [personas, setPersonas] = useState<PersonaSummary[]>(cachedPersonas ?? [])
  const [loading, setLoading] = useState(cachedPersonas === null)
  const [loadError, setLoadError] = useState('')
  const [platformFilter, setPlatformFilter] = useState<'all' | PersonaPlatform>('all')
  const [syncingAll, setSyncingAll] = useState(false)
  const [syncingId, setSyncingId] = useState<string | null>(null)
  const [togglingAutoSyncId, setTogglingAutoSyncId] = useState<string | null>(null)

  const [vaultStatus, setVaultStatus] = useState<VaultStatus>({ initialized: false, unlocked: false })
  const [vaultDialogOpen, setVaultDialogOpen] = useState(false)
  const [vaultDialogMode, setVaultDialogMode] = useState<VaultDialogMode>('init')

  // Discover dialog
  const [discoverOpen, setDiscoverOpen] = useState(false)
  const [discoverHostId, setDiscoverHostId] = useState<string>(LOCAL_HOST_ID)
  const [discovering, setDiscovering] = useState(false)
  const [discovered, setDiscovered] = useState<DiscoveredPersona[]>([])
  const [adoptingPath, setAdoptingPath] = useState<string | null>(null)

  // Remote hosts & multi-host bindings
  const [remoteHosts, setRemoteHosts] = useState<RemoteHostSummary[]>([])
  const [detailHostId, setDetailHostId] = useState<string>(LOCAL_HOST_ID)
  const [bindHostId, setBindHostId] = useState<string>('')
  const [bindRemotePath, setBindRemotePath] = useState<string>('')
  const [bindingRemote, setBindingRemote] = useState(false)
  const [syncingHostBinding, setSyncingHostBinding] = useState<string | null>(null)

  // Restore unbound persona dialog
  const [restoreTarget, setRestoreTarget] = useState<PersonaSummary | null>(null)
  const [restorePath, setRestorePath] = useState('')
  const [restoreDefaultPath, setRestoreDefaultPath] = useState('')
  const [restoreError, setRestoreError] = useState('')
  const [restoring, setRestoring] = useState(false)
  const [restoreLocalOrcaBots, setRestoreLocalOrcaBots] = useState<DiscoveredPersona[]>([])
  const [restoreCheckingLocal, setRestoreCheckingLocal] = useState(false)

  // Delete dialog
  const [deleteTarget, setDeleteTarget] = useState<PersonaSummary | null>(null)
  const [deleteMirror, setDeleteMirror] = useState(false)
  const [deleteLocal, setDeleteLocal] = useState(false)
  const [deleting, setDeleting] = useState(false)

  // Detail modal
  const [detail, setDetail] = useState<PersonaDetail | null>(null)
  const [detailTab, setDetailTab] = useState<DetailTab>('core')
  const [selectedFile, setSelectedFile] = useState<string>('')
  const [fileContent, setFileContent] = useState<string>('')
  const [fileDirty, setFileDirty] = useState(false)
  const [fileLoading, setFileLoading] = useState(false)
  const [fileError, setFileError] = useState('')
  const [fileSaving, setFileSaving] = useState(false)
  const [newMemoryPath, setNewMemoryPath] = useState('')
  const [addingMemory, setAddingMemory] = useState(false)

  // Conflicts merge editor
  const [selectedConflict, setSelectedConflict] = useState<string>('')
  const [mergeDraft, setMergeDraft] = useState<string>('')
  const [resolvingConflict, setResolvingConflict] = useState(false)

  // Add skills from library dialog
  const [skillPickerOpen, setSkillPickerOpen] = useState(false)
  const [librarySkills, setLibrarySkills] = useState<Array<{ id: string; name: string; category: string }>>([])
  const [selectedSkillIDs, setSelectedSkillIDs] = useState<string[]>([])
  const [addingSkills, setAddingSkills] = useState(false)

  const loadList = useCallback(async (silent = false) => {
    if (!silent) setLoading(true)
    setLoadError('')
    try {
      const [list, vStatus] = await Promise.all([ListPersonas(), GetVaultStatus()])
      const safe = list ?? []
      cachedPersonas = safe
      setPersonas(safe)
      setVaultStatus(vStatus)
    } catch (err: any) {
      setLoadError(String(err?.message ?? err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadList(cachedPersonas !== null)
    return subscribeToEvents(register, [
      ['git.sync.completed', () => { void loadList(true) }],
      ['backup.completed', () => { void loadList(true) }],
    ])
  }, [loadList])

  const openVaultDialog = (mode: VaultDialogMode) => {
    setVaultDialogMode(mode)
    setVaultDialogOpen(true)
  }

  const handleVaultStatusChange = (next: VaultStatus) => {
    setVaultStatus(next)
    void loadList(true)
    if (detail) {
      void refreshDetail(detail.id, selectedFile)
    }
  }

  const notifyReport = (report: PersonaSyncReport) => {
    if (report.conflicts?.length > 0) {
      toast.error(t('personas.syncHasConflicts', { count: report.conflicts.length }))
      return
    }
    if (report.lockedSecrets?.length > 0) {
      if (!vaultStatus.initialized) {
        openVaultDialog('init')
      } else {
        toast.info(t('personas.syncHasLocked', { count: report.lockedSecrets.length }))
      }
      return
    }
    toast.success(
      t('personas.syncCompleted', {
        toMirror: (report.localToMirror?.length ?? 0) + (report.deletedFromMirror?.length ?? 0),
        toLocal: (report.mirrorToLocal?.length ?? 0) + (report.deletedFromLocal?.length ?? 0),
      }),
    )
  }

  const loadDiscoverForHost = async (hostId: string) => {
    setDiscoverHostId(hostId)
    setDiscovering(true)
    setDiscovered([])
    try {
      const items = hostId === LOCAL_HOST_ID
        ? await DiscoverPersonas()
        : await DiscoverPersonasOnHost(hostId)
      setDiscovered(items ?? [])
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setDiscovering(false)
    }
  }

  const handleOpenDiscover = async () => {
    setDiscoverOpen(true)
    ListRemoteHosts().then(list => setRemoteHosts((list ?? []).filter(h => h.enabled && !h.hidden))).catch(() => {})
    await loadDiscoverForHost(LOCAL_HOST_ID)
  }

  const handleAdoptDiscovered = async (item: DiscoveredPersona) => {
    setAdoptingPath(item.localPath)
    try {
      const isRemote = discoverHostId !== LOCAL_HOST_ID
      const res = isRemote
        ? (item.matchedPersonaId
            ? await BindPersonaToHost({
                personaId: item.matchedPersonaId,
                hostId: discoverHostId,
                targetPath: item.localPath,
              })
            : await AdoptPersonaOnHost({
                hostId: discoverHostId,
                platform: item.platform,
                targetPath: item.localPath,
                name: item.name,
                slug: item.slug,
              }))
        : (item.matchedPersonaId
            ? await BindRestoredPersona({
                personaId: item.matchedPersonaId,
                localPath: item.localPath,
              })
            : await AdoptPersona({
                platform: item.platform,
                localPath: item.localPath,
                name: item.name,
                slug: item.slug,
              }))
      notifyReport(res.report)
      setDiscovered(prev => prev.map(d => (d.localPath === item.localPath ? { ...d, alreadyManaged: true } : d)))
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setAdoptingPath(null)
    }
  }

  useEffect(() => {
    ListRemoteHosts().then(list => setRemoteHosts((list ?? []).filter(h => h.enabled && !h.hidden))).catch(() => {})
  }, [])

  const handleSelectDetailHost = async (personaID: string, hostId: string) => {
    setDetailHostId(hostId)
    try {
      const next = hostId === LOCAL_HOST_ID
        ? await GetPersonaDetail(personaID)
        : await GetPersonaDetailOnHost(personaID, hostId)
      setDetail(next)
      if (next.conflicts?.length > 0) {
        setSelectedConflict(next.conflicts[0].relPath)
        setMergeDraft(next.conflicts[0].localContent || next.conflicts[0].mirrorContent || '')
      } else {
        setSelectedConflict('')
        setMergeDraft('')
      }
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleBindRemoteHost = async () => {
    if (!detail || !bindHostId) return
    setBindingRemote(true)
    try {
      const res = await BindPersonaToHost({
        personaId: detail.id,
        hostId: bindHostId,
        targetPath: bindRemotePath.trim() || undefined,
      })
      notifyReport(res.report)
      setBindHostId('')
      setBindRemotePath('')
      const refreshed = await GetPersonaDetail(detail.id)
      setDetail(refreshed)
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setBindingRemote(false)
    }
  }

  const handleSyncHostBinding = async (personaID: string, hostId: string) => {
    setSyncingHostBinding(hostId)
    try {
      const report = hostId === LOCAL_HOST_ID
        ? await SyncPersona(personaID)
        : await SyncPersonaOnHost(personaID, hostId)
      notifyReport(report)
      await loadList(true)
      if (detail?.id === personaID) {
        await handleSelectDetailHost(personaID, detailHostId)
      }
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setSyncingHostBinding(null)
    }
  }

  const handleUnbindRemoteHost = async (personaID: string, hostId: string) => {
    try {
      const updated = await UnbindPersonaFromHost(personaID, hostId, false)
      setDetailHostId(LOCAL_HOST_ID)
      setDetail(updated)
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleSyncAll = async () => {
    setSyncingAll(true)
    try {
      const reports = await SyncAllPersonas()
      if (!reports || reports.length === 0) {
        toast.info(t('personas.noAutoSyncEnabled'))
        return
      }
      let toMirror = 0
      let toLocal = 0
      let conflicts = 0
      let locked = 0
      for (const r of reports) {
        toMirror += (r.localToMirror?.length ?? 0) + (r.deletedFromMirror?.length ?? 0)
        toLocal += (r.mirrorToLocal?.length ?? 0) + (r.deletedFromLocal?.length ?? 0)
        conflicts += r.conflicts?.length ?? 0
        locked += r.lockedSecrets?.length ?? 0
      }
      if (conflicts > 0) {
        toast.error(t('personas.syncHasConflicts', { count: conflicts }))
      } else if (locked > 0) {
        if (!vaultStatus.initialized) {
          openVaultDialog('init')
        } else {
          toast.info(t('personas.syncHasLocked', { count: locked }))
        }
      } else {
        toast.success(t('personas.syncCompleted', { toMirror, toLocal }))
      }
      await loadList(true)
      if (detail) await refreshDetail(detail.id, selectedFile)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setSyncingAll(false)
    }
  }

  const handleToggleAutoSync = async (p: PersonaSummary) => {
    setTogglingAutoSyncId(p.id)
    try {
      const updated = await SetPersonaAutoSync(p.id, !p.autoSync)
      setPersonas(prev => {
        const next = prev.map(item => (item.id === updated.id ? updated : item))
        cachedPersonas = next
        return next
      })
      if (detail?.id === updated.id) {
        setDetail(prev => (prev ? { ...prev, autoSync: updated.autoSync } : prev))
      }
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setTogglingAutoSyncId(null)
    }
  }

  const handleSyncOne = async (personaID: string) => {
    setSyncingId(personaID)
    try {
      const report = await SyncPersona(personaID)
      notifyReport(report)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      await loadList(true)
      if (detail?.id === personaID) {
        await refreshDetail(personaID, selectedFile)
      }
      setSyncingId(null)
    }
  }

  const normalizePathForMatch = (raw: string) =>
    raw.trim().replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase()

  const refreshLocalOrcaBotsForRestore = async (p: PersonaSummary, fallbackPath?: string) => {
    setRestoreCheckingLocal(true)
    setRestoreError('')
    try {
      const items = await DiscoverPersonas()
      const selfPath = p.localPath ? normalizePathForMatch(p.localPath) : ''
      const unmanagedOrca = (items ?? []).filter(
        item =>
          item.platform === 'orca' &&
          (!item.alreadyManaged || (selfPath !== '' && normalizePathForMatch(item.localPath) === selfPath)),
      )
      setRestoreLocalOrcaBots(unmanagedOrca)
      if (fallbackPath !== undefined) {
        const normFallback = normalizePathForMatch(fallbackPath)
        const exact = unmanagedOrca.find(item => normalizePathForMatch(item.localPath) === normFallback)
        const bySlugOrName = unmanagedOrca.find(
          item => item.slug.toLowerCase() === p.slug.toLowerCase() || item.name.toLowerCase() === p.name.toLowerCase(),
        )
        setRestorePath((exact ?? bySlugOrName)?.localPath ?? fallbackPath)
      }
    } catch {
      setRestoreLocalOrcaBots([])
      if (fallbackPath !== undefined) {
        setRestorePath(fallbackPath)
      }
    } finally {
      setRestoreCheckingLocal(false)
    }
  }

  const handleOpenRestore = async (p: PersonaSummary) => {
    setRestoreTarget(p)
    setRestoreError('')
    setRestoreLocalOrcaBots([])
    let defPath = ''
    try {
      defPath = (await GetPersonaDefaultRestorePath(p.id)) ?? ''
    } catch {
      defPath = ''
    }
    setRestoreDefaultPath(defPath)
    setRestorePath(defPath)
    if (p.platform === 'orca') {
      await refreshLocalOrcaBotsForRestore(p, defPath)
    }
  }

  const matchedLocalOrcaBot = useMemo(() => {
    if (!restoreTarget || restoreTarget.platform !== 'orca' || !restorePath.trim()) return null
    const norm = normalizePathForMatch(restorePath)
    return restoreLocalOrcaBots.find(item => normalizePathForMatch(item.localPath) === norm) ?? null
  }, [restoreTarget, restorePath, restoreLocalOrcaBots])

  const orcaRestoreBlockedByDefault =
    restoreTarget?.platform === 'orca' &&
    !matchedLocalOrcaBot &&
    restoreDefaultPath.trim() !== '' &&
    normalizePathForMatch(restorePath) === normalizePathForMatch(restoreDefaultPath)

  const handleCopyOrcaName = async (name: string) => {
    try {
      await copyTextToClipboard(name)
      toast.success(t('personas.restoreOrcaNameCopied'))
    } catch {
      toast.error(t('personas.restoreOrcaCopyFailed'))
    }
  }

  const handleConfirmRestore = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!restoreTarget) return
    setRestoring(true)
    setRestoreError('')
    try {
      const res = await BindRestoredPersona({
        personaId: restoreTarget.id,
        localPath: restorePath.trim() || undefined,
      })
      notifyReport(res.report)
      setRestoreTarget(null)
      await loadList(true)
    } catch (err: any) {
      const promptMode = resolveVaultPromptMode(err, vaultStatus)
      if (promptMode) {
        openVaultDialog(promptMode)
        return
      }
      const msg = String(err?.message ?? err)
      setRestoreError(msg)
      toast.error(msg)
    } finally {
      setRestoring(false)
    }
  }

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await DeletePersona(deleteTarget.id, deleteMirror, deleteLocal)
      if (detail?.id === deleteTarget.id) setDetail(null)
      setDeleteTarget(null)
      setDeleteMirror(false)
      setDeleteLocal(false)
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setDeleting(false)
    }
  }

  const loadFileContent = useCallback(async (personaID: string, relPath: string) => {
    setSelectedFile(relPath)
    setFileDirty(false)
    setFileError('')
    if (!relPath) {
      setFileContent('')
      return
    }
    setFileLoading(true)
    try {
      const content = await ReadPersonaFile(personaID, relPath)
      setFileContent(content ?? '')
    } catch (err: any) {
      setFileContent('')
      const promptMode = resolveVaultPromptMode(err, vaultStatus)
      if (promptMode) {
        openVaultDialog(promptMode)
      }
      setFileError(String(err?.message ?? err))
    } finally {
      setFileLoading(false)
    }
  }, [])

  const refreshDetail = useCallback(async (personaID: string, preferredFile?: string) => {
    const next = await GetPersonaDetail(personaID)
    setDetail(next)
    if (next.conflicts?.length > 0) {
      const targetConflict = next.conflicts.find(c => c.relPath === selectedConflict) ?? next.conflicts[0]
      setSelectedConflict(targetConflict.relPath)
      setMergeDraft(targetConflict.localContent || targetConflict.mirrorContent || '')
    }
    if (preferredFile) {
      await loadFileContent(personaID, preferredFile)
    }
  }, [loadFileContent, selectedConflict])

  const openDetail = async (p: PersonaSummary, initialTab?: DetailTab) => {
    try {
      const d = await GetPersonaDetail(p.id)
      setDetail(d)
      const tab: DetailTab = initialTab ?? (d.conflicts?.length > 0 ? 'conflicts' : 'core')
      setDetailTab(tab)
      if (d.conflicts?.length > 0) {
        setSelectedConflict(d.conflicts[0].relPath)
        setMergeDraft(d.conflicts[0].localContent || d.conflicts[0].mirrorContent || '')
      }
      const firstInTab = d.files.find(f =>
        tab === 'core' ? (f.group === 'core' || f.group === 'other') : f.group === tab,
      )
      if (firstInTab && !firstInTab.locked) {
        await loadFileContent(d.id, firstInTab.relPath)
      } else {
        setSelectedFile(firstInTab?.relPath ?? '')
        setFileContent('')
        setFileError(firstInTab?.locked ? t('personas.secretLockedBanner') : '')
      }
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleSaveFile = async () => {
    if (!detail || !selectedFile) return
    setFileSaving(true)
    try {
      const updated = await SavePersonaFile(detail.id, selectedFile, fileContent)
      setDetail(updated)
      setFileDirty(false)
      toast.success(t('personas.fileSaved'))
      await loadList(true)
    } catch (err: any) {
      const promptMode = resolveVaultPromptMode(err, vaultStatus)
      if (promptMode) {
        openVaultDialog(promptMode)
        return
      }
      const msg = String(err?.message ?? err)
      if (msg.includes('modified locally')) {
        toast.error(t('personas.fileConflictError'))
        await refreshDetail(detail.id)
        setDetailTab('conflicts')
      } else {
        toast.error(msg)
      }
    } finally {
      setFileSaving(false)
    }
  }

  const handleCreateMemoryFile = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!detail || !newMemoryPath.trim()) return
    const rel = newMemoryPath.trim()
    setAddingMemory(true)
    try {
      const updated = await SavePersonaFile(detail.id, rel, `# ${rel}\n\n`)
      setDetail(updated)
      setNewMemoryPath('')
      await loadFileContent(detail.id, rel)
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setAddingMemory(false)
    }
  }

  const handleDeleteFile = async (relPath: string) => {
    if (!detail) return
    try {
      const updated = await DeletePersonaFile(detail.id, relPath)
      setDetail(updated)
      if (selectedFile === relPath) {
        setSelectedFile('')
        setFileContent('')
        setFileDirty(false)
      }
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleOpenSkillPicker = async () => {
    try {
      const all = await ListSkills()
      const existingNames = new Set((detail?.skills ?? []).map(s => s.name))
      setLibrarySkills(
        (all ?? [])
          .filter((s: any) => !existingNames.has(s.name))
          .map((s: any) => ({ id: s.id, name: s.name, category: s.category })),
      )
      setSelectedSkillIDs([])
      setSkillPickerOpen(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleAddSkillsFromLibrary = async () => {
    if (!detail || selectedSkillIDs.length === 0) return
    setAddingSkills(true)
    try {
      const updated = await AddLibrarySkillsToPersona(detail.id, selectedSkillIDs)
      setDetail(updated)
      setSkillPickerOpen(false)
      toast.success(t('common.save'))
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setAddingSkills(false)
    }
  }

  const handleRemoveSkill = async (skillName: string) => {
    if (!detail) return
    try {
      const updated = await RemovePersonaSkill(detail.id, skillName)
      setDetail(updated)
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    }
  }

  const handleResolveConflict = async (
    conflict: PersonaConflictView,
    resolution: 'keep_local' | 'use_mirror' | 'manual_merge',
  ) => {
    if (!detail) return
    setResolvingConflict(true)
    try {
      const updated = detailHostId !== LOCAL_HOST_ID
        ? await ResolvePersonaConflictOnHost({
            personaId: detail.id,
            hostId: detailHostId,
            relPath: conflict.relPath,
            resolution,
            mergedContent: resolution === 'manual_merge' ? mergeDraft : undefined,
          })
        : await ResolvePersonaConflict({
            personaId: detail.id,
            relPath: conflict.relPath,
            resolution,
            mergedContent: resolution === 'manual_merge' ? mergeDraft : undefined,
          })
      setDetail(updated)
      if (updated.conflicts?.length > 0) {
        setSelectedConflict(updated.conflicts[0].relPath)
        setMergeDraft(updated.conflicts[0].localContent || updated.conflicts[0].mirrorContent || '')
      } else {
        setSelectedConflict('')
        setMergeDraft('')
      }
      toast.success(t('personas.conflictResolved'))
      await loadList(true)
    } catch (err: any) {
      toast.error(String(err?.message ?? err))
    } finally {
      setResolvingConflict(false)
    }
  }

  const filteredPersonas = useMemo(() => {
    if (platformFilter === 'all') return personas
    return personas.filter(p => p.platform === platformFilter)
  }, [personas, platformFilter])

  const platformLabel = (platform: PersonaPlatform) => {
    switch (platform) {
      case 'orca': return t('personas.platformOrca')
      case 'openclaw': return t('personas.platformOpenClaw')
      case 'hermes': return t('personas.platformHermes')
      default: return t('personas.platformCustom')
    }
  }

  const renderStatusPill = (p: PersonaSummary) => {
    switch (p.syncStatus) {
      case 'synced':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--color-success)', background: 'rgba(74,222,128,0.12)' }}>
            <Check size={11} /> {t('personas.statusSynced')}
          </span>
        )
      case 'conflict':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--color-error)', background: 'rgba(248,113,113,0.12)' }}>
            <AlertTriangle size={11} /> {t('personas.statusConflict', { count: p.conflictCount })}
          </span>
        )
      case 'locked_secret':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--color-warning)', background: 'rgba(251,191,36,0.12)' }}>
            <Lock size={11} /> {t('personas.statusLockedSecret', { count: p.lockedCount })}
          </span>
        )
      case 'unbound':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--text-secondary)', background: 'var(--bg-elevated)' }}>
            <Download size={11} /> {t('personas.statusUnbound')}
          </span>
        )
      case 'local_ahead':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--accent-primary)', background: 'var(--accent-glow)' }}>
            {t('personas.statusLocalAhead', { count: p.localAhead })}
          </span>
        )
      case 'mirror_ahead':
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--accent-primary)', background: 'var(--accent-glow)' }}>
            {t('personas.statusMirrorAhead', { count: p.mirrorAhead })}
          </span>
        )
      default:
        return (
          <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{ color: 'var(--color-warning)', background: 'rgba(251,191,36,0.12)' }}>
            {t('personas.statusDiverged')}
          </span>
        )
    }
  }

  const tabFiles = useMemo(() => {
    if (!detail) return []
    return detail.files.filter(f => {
      if (detailTab === 'core') return f.group === 'core' || f.group === 'other'
      if (detailTab === 'memory') return f.group === 'memory'
      if (detailTab === 'secret') return f.group === 'secret'
      return false
    })
  }, [detail, detailTab])

  const activeConflict = useMemo(() => {
    if (!detail?.conflicts?.length) return null
    return detail.conflicts.find(c => c.relPath === selectedConflict) ?? detail.conflicts[0]
  }, [detail, selectedConflict])

  const browseInto = async (setter: (val: string) => void) => {
    const dir = await shell.OpenFolderDialog('')
    if (dir) setter(dir)
  }

  return (
    <div className="flex min-h-full flex-col gap-5 p-6">
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2.5 text-xl font-semibold tracking-tight" style={{ color: 'var(--text-primary)' }}>
            <UserRoundCog size={20} style={{ color: 'var(--accent-primary)' }} />
            {t('personas.title')}
          </h2>
          <p className="mt-1 text-xs" style={{ color: 'var(--text-muted)' }}>
            {t('personas.subtitle')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={handleOpenDiscover} icon={<ScanSearch size={14} />}>
            {t('personas.discover')}
          </GlassButton>
          <GlassButton
            size="sm"
            title={t('personas.syncAllHint')}
            onClick={handleSyncAll}
            disabled={syncingAll}
            icon={<RefreshCw size={14} className={syncingAll ? 'animate-spin' : ''} />}
          >
            {t('personas.syncAll')}
          </GlassButton>
        </div>
      </div>

      {/* Master Password Vault Action Banner (only shown when locked or secrets need setup) */}
      {vaultStatus.initialized && !vaultStatus.unlocked && (
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-xl px-4 py-2.5"
          style={{
            background: 'rgba(251,191,36,0.08)',
            border: '1px solid rgba(251,191,36,0.28)',
          }}
        >
          <span className="inline-flex items-center gap-2 text-xs" style={{ color: 'var(--color-warning)' }}>
            <Lock size={14} />
            {t('vault.statusLocked')} — {t('personas.secretLockedBanner')}
          </span>
          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => openVaultDialog('unlock')}>
            {t('vault.actionUnlock')}
          </GlassButton>
        </div>
      )}
      {!vaultStatus.initialized && personas.some(p => p.secretCount > 0) && (
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-xl px-4 py-2.5"
          style={{
            background: 'rgba(251,191,36,0.08)',
            border: '1px solid rgba(251,191,36,0.28)',
          }}
        >
          <span className="inline-flex items-center gap-2 text-xs" style={{ color: 'var(--color-warning)' }}>
            <Lock size={14} />
            {t('personas.vaultNotInitHint')}
          </span>
          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => openVaultDialog('init')}>
            {t('vault.actionInit')}
          </GlassButton>
        </div>
      )}

      {/* Platform Filter Tabs */}
      <div className="flex flex-wrap items-center gap-1.5">
        {PLATFORMS.map(pf => {
          const active = platformFilter === pf
          return (
            <button
              key={pf}
              type="button"
              onClick={() => setPlatformFilter(pf)}
              className="rounded-lg px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer"
              style={{
                background: active ? 'var(--accent-glow)' : 'var(--bg-surface)',
                color: active ? 'var(--accent-primary)' : 'var(--text-secondary)',
                border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
              }}
            >
              {pf === 'all' ? t('personas.filterAll') : platformLabel(pf)}
            </button>
          )
        })}
      </div>

      {/* Main Content */}
      {loading ? (
        <div className="flex flex-1 items-center justify-center text-sm" style={{ color: 'var(--text-muted)' }}>
          {t('common.loading')}
        </div>
      ) : loadError && personas.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 text-sm" style={{ color: 'var(--text-muted)' }}>
          <p>{t('common.loadFailed')}: {loadError}</p>
          <GlassButton size="sm" onClick={() => void loadList()}>{t('common.retry')}</GlassButton>
        </div>
      ) : filteredPersonas.length === 0 ? (
        <div
          className="flex flex-1 flex-col items-center justify-center gap-3 rounded-2xl p-10 text-center"
          style={{ background: 'var(--bg-surface)', border: '1px dashed var(--border-base)' }}
        >
          <UserRoundCog size={32} style={{ color: 'var(--text-muted)' }} />
          <p className="text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{t('personas.empty')}</p>
          <p className="max-w-md text-xs" style={{ color: 'var(--text-muted)' }}>{t('personas.emptyHint')}</p>
          <div className="mt-2 flex items-center gap-2">
            <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={handleOpenDiscover} icon={<ScanSearch size={14} />}>
              {t('personas.discover')}
            </GlassButton>
            <GlassButton size="sm" onClick={() => navigate('/settings?tab=personas')}>
              {t('personas.goToDirSettings')}
            </GlassButton>
          </div>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {filteredPersonas.map(p => (
            <div
              key={p.id}
              onClick={() => void openDetail(p)}
              className="group flex flex-col justify-between gap-3 rounded-2xl p-4 transition-all cursor-pointer"
              style={{
                background: 'var(--bg-surface)',
                border: '1px solid var(--border-base)',
              }}
            >
              <div className="flex flex-col gap-2.5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span
                        className="rounded-md px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide"
                        style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }}
                      >
                        {platformLabel(p.platform)}
                      </span>
                      {p.agent && (
                        <span
                          className="rounded-md px-1.5 py-0.5 text-[10px]"
                          style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)' }}
                        >
                          {p.agent}
                        </span>
                      )}
                    </div>
                    <h3 className="mt-1.5 truncate text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>
                      {p.name}
                    </h3>
                    <p className="truncate font-mono text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      {p.bound ? p.localPath : p.slug}
                    </p>
                  </div>
                  {renderStatusPill(p)}
                </div>

                <div className="flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                  <span>{t('personas.filesCount', { count: p.fileCount })}</span>
                  <span>·</span>
                  <span>{t('personas.memoryCount', { count: p.memoryCount })}</span>
                  <span>·</span>
                  <span>{t('personas.skillsCount', { count: p.skillCount })}</span>
                  {p.secretCount > 0 && (
                    <>
                      <span>·</span>
                      <span className="inline-flex items-center gap-1" style={{ color: p.lockedCount > 0 ? 'var(--color-warning)' : 'var(--text-secondary)' }}>
                        <Shield size={11} />
                        {t('personas.secretsCount', { count: p.secretCount })}
                      </span>
                    </>
                  )}
                </div>
                {p.hostBindings && p.hostBindings.length > 0 && (
                  <div className="flex flex-wrap items-center gap-1.5">
                    {p.hostBindings.map(hb => (
                      <span
                        key={`${hb.hostId}:${hb.targetPath}`}
                        className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                        style={{
                          background: hb.isLocal ? 'var(--bg-hover)' : 'var(--accent-glow)',
                          color: hb.isLocal ? 'var(--text-secondary)' : 'var(--accent-primary)',
                        }}
                        title={hb.targetPath}
                      >
                        <Server size={10} />
                        <span>{hb.isLocal ? t('remoteHosts.localHost') : hb.hostName}</span>
                      </span>
                    ))}
                  </div>
                )}
                {p.lastSyncError && (
                  <p
                    className="truncate rounded-md px-2 py-1 text-[11px]"
                    title={p.lastSyncError}
                    style={{ color: 'var(--color-error)', background: 'rgba(248,113,113,0.1)' }}
                  >
                    {p.lastSyncError}
                  </p>
                )}
              </div>

              <div
                className="flex items-center justify-between gap-2 pt-2.5"
                style={{ borderTop: '1px solid var(--border-base)' }}
                onClick={e => e.stopPropagation()}
              >
                <div className="flex items-center gap-1.5">
                  {p.bound ? (
                    <GlassButton
                      size="sm"
                      disabled={syncingId === p.id}
                      onClick={() => void handleSyncOne(p.id)}
                      icon={<RefreshCw size={12} className={syncingId === p.id ? 'animate-spin' : ''} />}
                    >
                      {t('personas.syncNow')}
                    </GlassButton>
                  ) : (
                    <GlassButton
                      size="sm"
                      material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
                      onClick={() => void handleOpenRestore(p)}
                      icon={<Download size={12} />}
                    >
                      {t('personas.restoreToLocal')}
                    </GlassButton>
                  )}
                  {p.conflictCount > 0 && (
                    <GlassButton
                      size="sm"
                      onClick={() => void openDetail(p, 'conflicts')}
                      icon={<AlertTriangle size={12} />}
                    >
                      {t('personas.tabConflicts')}
                    </GlassButton>
                  )}
                </div>

                <div className="flex items-center gap-2">
                  {p.bound && (
                    <button
                      type="button"
                      role="switch"
                      aria-checked={p.autoSync}
                      disabled={togglingAutoSyncId === p.id}
                      title={t('personas.autoSyncTooltip')}
                      onClick={() => void handleToggleAutoSync(p)}
                      className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-60"
                      style={{
                        color: p.autoSync ? 'var(--accent-primary)' : 'var(--text-muted)',
                        background: p.autoSync ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                        border: p.autoSync ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
                      }}
                    >
                      <span
                        className="relative inline-flex h-3.5 w-6 shrink-0 items-center rounded-full transition-colors"
                        style={{ background: p.autoSync ? 'var(--accent-primary)' : 'var(--border-base)' }}
                      >
                        <span
                          className={`inline-block h-2.5 w-2.5 rounded-full bg-white transition-transform ${
                            p.autoSync ? 'translate-x-3' : 'translate-x-0.5'
                          }`}
                        />
                      </span>
                      <span>{t('personas.autoSyncLabel')}</span>
                    </button>
                  )}
                  {p.bound && p.localPath && (
                    <GlassButton
                      size="sm"
                      material="clear"
                      title={t('personas.openDir')}
                      onClick={() => { void shell.OpenPath(p.localPath!) }}
                      icon={<FolderOpen size={13} />}
                    />
                  )}
                  <GlassButton
                    size="sm"
                    material="clear"
                    title={t('common.delete')}
                    onClick={() => {
                      setDeleteTarget(p)
                      setDeleteMirror(false)
                      setDeleteLocal(false)
                    }}
                    icon={<Trash2 size={13} />}
                  />
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Vault Password Dialog */}
      <VaultDialog
        open={vaultDialogOpen}
        mode={vaultDialogMode}
        onOpenChange={setVaultDialogOpen}
        onStatusChange={handleVaultStatusChange}
      />

      {/* Discover Dialog */}
      <GlassDialog open={discoverOpen} onOpenChange={setDiscoverOpen}>
        <GlassDialogContent className="w-[min(38rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('personas.discoverTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('personas.discoverDesc')}</GlassDialogDescription>
          {remoteHosts.length > 0 && (
            <div className="flex items-center gap-2">
              <span className="text-xs shrink-0" style={{ color: 'var(--text-secondary)' }}>{t('remoteHosts.personaTargetHost')}:</span>
              <select
                value={discoverHostId}
                onChange={e => void loadDiscoverForHost(e.target.value)}
                className="input-base rounded-lg px-2.5 py-1.5 text-xs flex-1"
              >
                <option value={LOCAL_HOST_ID}>{t('remoteHosts.localHost')}</option>
                {remoteHosts.map(rh => (
                  <option key={rh.id} value={rh.id}>{rh.name} ({rh.endpointLabel})</option>
                ))}
              </select>
            </div>
          )}
          <div className="flex max-h-80 flex-col gap-2 overflow-y-auto">
            {discovering ? (
              <p className="py-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</p>
            ) : discovered.length === 0 ? (
              <p className="py-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>{t('personas.discoverEmpty')}</p>
            ) : (
              discovered.map(item => (
                <div
                  key={item.localPath}
                  className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase"
                        style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }}>
                        {platformLabel(item.platform)}
                      </span>
                      <span className="truncate text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{item.name}</span>
                      {item.hasSecrets && <Lock size={12} style={{ color: 'var(--color-warning)' }} />}
                    </div>
                    <p className="truncate font-mono text-[11px]" style={{ color: 'var(--text-muted)' }}>{item.localPath}</p>
                    <p className="text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                      {t('personas.filesCount', { count: item.fileCount })} · {t('personas.skillsCount', { count: item.skillCount })}
                    </p>
                    {!item.alreadyManaged && item.matchedPersonaId && (
                      <p className="mt-0.5 text-[11px]" style={{ color: 'var(--accent-primary)' }}>
                        {t('personas.matchedCloudHint', { name: item.matchedPersonaName || item.name })}
                      </p>
                    )}
                  </div>
                  {item.alreadyManaged ? (
                    <span className="text-xs font-medium shrink-0" style={{ color: 'var(--color-success)' }}>
                      {t('personas.alreadyManaged')}
                    </span>
                  ) : (
                    <GlassButton
                      size="sm"
                      material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
                      disabled={adoptingPath === item.localPath}
                      onClick={() => void handleAdoptDiscovered(item)}
                    >
                      {item.matchedPersonaId ? t('personas.bindAndRestore') : t('personas.adopt')}
                    </GlassButton>
                  )}
                </div>
              ))
            )}
          </div>
          <GlassDialogFooter>
            <GlassButton size="sm" onClick={() => { setDiscoverOpen(false); navigate('/settings?tab=personas') }}>
              {t('personas.goToDirSettings')}
            </GlassButton>
            <GlassButton size="sm" onClick={() => setDiscoverOpen(false)}>{t('common.close')}</GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Restore Unbound Persona Dialog */}
      <GlassDialog open={restoreTarget !== null} onOpenChange={open => { if (!open) setRestoreTarget(null) }}>
        <GlassDialogContent className={restoreTarget?.platform === 'orca' ? 'w-[min(38rem,calc(100%-2rem))]' : 'w-[min(32rem,calc(100%-2rem))]'}>
          <GlassDialogTitle>{t('personas.restoreTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('personas.restoreDesc')}</GlassDialogDescription>
          {restoreTarget?.platform === 'orca' && (
            <div
              className="flex flex-col gap-2.5 rounded-xl p-3.5 text-xs"
              style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold" style={{ color: 'var(--text-primary)' }}>
                  {t('personas.restoreOrcaGuideTitle')}
                </span>
                <GlassButton
                  type="button"
                  size="sm"
                  disabled={restoreCheckingLocal}
                  onClick={() => void refreshLocalOrcaBotsForRestore(restoreTarget)}
                  icon={<RefreshCw size={12} className={restoreCheckingLocal ? 'animate-spin' : ''} />}
                >
                  {t('personas.restoreOrcaRecheck')}
                </GlassButton>
              </div>
              <p className="leading-relaxed" style={{ color: 'var(--text-secondary)' }}>
                {t('personas.restoreOrcaStep1')}
              </p>
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-[11px]"
                  style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                >
                  <span style={{ color: 'var(--text-muted)' }}>{t('personas.restoreOrcaRefName')}:</span>
                  <strong className="font-semibold">{restoreTarget.name}</strong>
                  <button
                    type="button"
                    title={t('personas.restoreOrcaCopyName')}
                    onClick={() => void handleCopyOrcaName(restoreTarget.name)}
                    className="ml-0.5 inline-flex items-center opacity-75 hover:opacity-100 cursor-pointer"
                    style={{ color: 'var(--accent-primary)' }}
                  >
                    <Copy size={11} />
                  </button>
                </span>
                {restoreTarget.agent && (
                  <span
                    className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-[11px]"
                    style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                  >
                    <span style={{ color: 'var(--text-muted)' }}>{t('personas.restoreOrcaRefAgent')}:</span>
                    <code className="font-mono">{restoreTarget.agent}</code>
                  </span>
                )}
                <span
                  className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-[11px]"
                  style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                >
                  <span style={{ color: 'var(--text-muted)' }}>{t('personas.restoreOrcaRefSlug')}:</span>
                  <code className="font-mono">{restoreTarget.slug}</code>
                </span>
              </div>
              <p className="leading-relaxed" style={{ color: 'var(--text-muted)' }}>
                {t('personas.restoreOrcaGeneratedNote')}
              </p>
              <p className="leading-relaxed" style={{ color: 'var(--text-secondary)' }}>
                {t('personas.restoreOrcaStep2')}
              </p>
              {matchedLocalOrcaBot ? (
                <div
                  className="flex items-center gap-2 rounded-lg px-3 py-2 text-[11px]"
                  style={{ color: 'var(--color-success)', background: 'rgba(74,222,128,0.1)', border: '1px solid rgba(74,222,128,0.28)' }}
                >
                  <Check size={13} className="shrink-0" />
                  <span>{t('personas.restoreOrcaDetectedOk', { name: matchedLocalOrcaBot.name })}</span>
                </div>
              ) : (
                <div
                  className="flex items-start gap-2 rounded-lg px-3 py-2 text-[11px]"
                  style={{ color: 'var(--color-warning)', background: 'rgba(251,191,36,0.1)', border: '1px solid rgba(251,191,36,0.3)' }}
                >
                  <AlertTriangle size={13} className="mt-0.5 shrink-0" />
                  <span>{t('personas.restoreOrcaDetectedMissing')}</span>
                </div>
              )}
              {restoreLocalOrcaBots.length > 0 && (
                <div className="flex flex-col gap-1.5">
                  <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                    {t('personas.restoreOrcaQuickPick')}
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {restoreLocalOrcaBots.map(bot => {
                      const selected = normalizePathForMatch(restorePath) === normalizePathForMatch(bot.localPath)
                      return (
                        <button
                          key={bot.localPath}
                          type="button"
                          onClick={() => setRestorePath(bot.localPath)}
                          className="rounded-lg px-2.5 py-1 text-[11px] font-medium transition-colors cursor-pointer"
                          style={{
                            background: selected ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                            color: selected ? 'var(--accent-primary)' : 'var(--text-secondary)',
                            border: selected ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
                          }}
                        >
                          {bot.name} · <span className="font-mono opacity-80">{bot.slug}</span>
                        </button>
                      )
                    })}
                  </div>
                </div>
              )}
            </div>
          )}
          {restoreTarget && restoreTarget.secretCount > 0 && !vaultStatus.unlocked && (
            <div className="rounded-lg px-3 py-2 text-xs"
              style={{ color: 'var(--color-warning)', background: 'rgba(251,191,36,0.1)', border: '1px solid rgba(251,191,36,0.3)' }}>
              {t('personas.restoreVaultHint')}
            </div>
          )}
          {restoreError && (
            <div
              className="rounded-lg px-3 py-2 text-xs"
              style={{ color: 'var(--color-error)', background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)' }}
            >
              {restoreError}
            </div>
          )}
          <form onSubmit={handleConfirmRestore} className="flex flex-col gap-3">
            <label className="flex flex-col gap-1 text-xs">
              <span style={{ color: 'var(--text-secondary)' }}>{t('personas.fieldLocalPath')}</span>
              <div className="flex gap-2">
                <input
                  value={restorePath}
                  onChange={e => { setRestorePath(e.target.value); setRestoreError('') }}
                  required
                  className="flex-1 rounded-lg px-3 py-2 font-mono text-xs outline-none"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                />
                <GlassButton type="button" size="sm" onClick={() => void browseInto(setRestorePath)}>
                  {t('personas.browse')}
                </GlassButton>
              </div>
            </label>
            <GlassDialogFooter>
              <GlassButton type="button" size="sm" onClick={() => setRestoreTarget(null)}>{t('common.cancel')}</GlassButton>
              <GlassButton
                type="submit"
                size="sm"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                disabled={restoring || orcaRestoreBlockedByDefault}
              >
                {restoring ? t('common.saving') : t('personas.restoreToLocal')}
              </GlassButton>
            </GlassDialogFooter>
          </form>
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete Persona Dialog */}
      <GlassDialog open={deleteTarget !== null} onOpenChange={open => { if (!open) setDeleteTarget(null) }}>
        <GlassDialogContent className="w-[min(30rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('personas.deleteTitle', { name: deleteTarget?.name ?? '' })}</GlassDialogTitle>
          <GlassDialogDescription>{t('personas.deleteDesc')}</GlassDialogDescription>
          <div className="flex flex-col gap-2.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
            <label className="flex items-start gap-2 cursor-pointer">
              <input type="checkbox" checked={deleteMirror} onChange={e => setDeleteMirror(e.target.checked)} className="mt-0.5" />
              <span>{t('personas.deleteMirrorOpt')}</span>
            </label>
            {deleteTarget?.bound && (
              <label className="flex items-start gap-2 cursor-pointer" style={{ color: 'var(--color-error)' }}>
                <input type="checkbox" checked={deleteLocal} onChange={e => setDeleteLocal(e.target.checked)} className="mt-0.5" />
                <span>{t('personas.deleteLocalOpt')}</span>
              </label>
            )}
          </div>
          <GlassDialogFooter>
            <GlassButton size="sm" onClick={() => setDeleteTarget(null)}>{t('common.cancel')}</GlassButton>
            <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" disabled={deleting} onClick={() => void handleConfirmDelete()}>
              {t('common.delete')}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Persona Detail Modal */}
      <GlassDialog open={detail !== null} onOpenChange={open => { if (!open) setDetail(null) }}>
        <GlassDialogContent className="w-[min(64rem,calc(100%-2rem))] max-h-[85vh]">
          {detail && (
            <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <GlassDialogTitle>{detail.name}</GlassDialogTitle>
                    <span className="rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase"
                      style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }}>
                      {platformLabel(detail.platform)}
                    </span>
                    {renderStatusPill(detail)}
                  </div>
                  <p className="truncate font-mono text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                    {detail.bound ? detail.localPath : detail.slug}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  {detail.bound ? (
                    <>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={detail.autoSync}
                        disabled={togglingAutoSyncId === detail.id}
                        title={t('personas.autoSyncTooltip')}
                        onClick={() => void handleToggleAutoSync(detail)}
                        className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer disabled:opacity-60"
                        style={{
                          color: detail.autoSync ? 'var(--accent-primary)' : 'var(--text-muted)',
                          background: detail.autoSync ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                          border: detail.autoSync ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
                        }}
                      >
                        <span
                          className="relative inline-flex h-3.5 w-6 shrink-0 items-center rounded-full transition-colors"
                          style={{ background: detail.autoSync ? 'var(--accent-primary)' : 'var(--border-base)' }}
                        >
                          <span
                            className={`inline-block h-2.5 w-2.5 rounded-full bg-white transition-transform ${
                              detail.autoSync ? 'translate-x-3' : 'translate-x-0.5'
                            }`}
                          />
                        </span>
                        <span>{t('personas.autoSyncLabel')}</span>
                      </button>
                      <GlassButton size="sm" onClick={() => void handleSyncOne(detail.id)} icon={<RefreshCw size={13} />}>
                        {t('personas.syncNow')}
                      </GlassButton>
                    </>
                  ) : (
                    <GlassButton
                      size="sm"
                      material="tinted"
                      className="bg-[var(--btn-primary-bg)] text-white"
                      onClick={() => {
                        const target = detail
                        setDetail(null)
                        void handleOpenRestore(target)
                      }}
                      icon={<Download size={13} />}
                    >
                      {t('personas.restoreToLocal')}
                    </GlassButton>
                  )}
                  <GlassButton size="sm" onClick={() => setDetail(null)}>{t('common.close')}</GlassButton>
                </div>
              </div>

              {/* Host Bindings Bar (Local + Remote Hosts) */}
              {(remoteHosts.length > 0 || (detail.hostBindings && detail.hostBindings.length > 1)) && (
                <div
                  className="rounded-xl p-2.5 flex flex-col gap-2"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-[11px] font-medium flex items-center gap-1.5" style={{ color: 'var(--text-secondary)' }}>
                      <Server size={12} />
                      {t('remoteHosts.hostBindingsTitle')}
                    </span>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {(detail.hostBindings ?? []).map(hb => {
                        const active = detailHostId === hb.hostId
                        return (
                          <div
                            key={`${hb.hostId}:${hb.targetPath}`}
                            className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11px]"
                            style={{
                              background: active ? 'var(--accent-glow)' : 'var(--bg-elevated)',
                              border: active ? '1px solid var(--border-accent)' : '1px solid var(--border-base)',
                              color: active ? 'var(--accent-primary)' : 'var(--text-primary)',
                            }}
                          >
                            <button
                              type="button"
                              onClick={() => void handleSelectDetailHost(detail.id, hb.hostId)}
                              className="font-medium cursor-pointer"
                              title={hb.targetPath}
                            >
                              {hb.isLocal ? t('remoteHosts.localHost') : hb.hostName}
                            </button>
                            <button
                              type="button"
                              disabled={syncingHostBinding === hb.hostId}
                              onClick={() => void handleSyncHostBinding(detail.id, hb.hostId)}
                              className="p-0.5 hover:opacity-80 cursor-pointer"
                              title={t('personas.syncNow')}
                            >
                              <RefreshCw size={11} className={syncingHostBinding === hb.hostId ? 'animate-spin' : ''} />
                            </button>
                            {!hb.isLocal && (
                              <button
                                type="button"
                                onClick={() => void handleUnbindRemoteHost(detail.id, hb.hostId)}
                                className="p-0.5 hover:opacity-80 cursor-pointer"
                                style={{ color: 'var(--color-error)' }}
                                title={t('remoteHosts.unbindHost')}
                              >
                                <Trash2 size={11} />
                              </button>
                            )}
                          </div>
                        )
                      })}
                    </div>
                  </div>
                  {remoteHosts.some(rh => !(detail.hostBindings ?? []).some(hb => hb.hostId === rh.id)) && (
                    <div className="flex flex-wrap items-center gap-2 pt-1" style={{ borderTop: '1px solid var(--border-base)' }}>
                      <select
                        value={bindHostId}
                        onChange={e => setBindHostId(e.target.value)}
                        className="input-base rounded-lg px-2 py-1 text-xs"
                      >
                        <option value="">{t('remoteHosts.bindRemoteHost')}...</option>
                        {remoteHosts
                          .filter(rh => !(detail.hostBindings ?? []).some(hb => hb.hostId === rh.id))
                          .map(rh => (
                            <option key={rh.id} value={rh.id}>{rh.name}</option>
                          ))}
                      </select>
                      {bindHostId && (
                        <>
                          <input
                            value={bindRemotePath}
                            onChange={e => setBindRemotePath(e.target.value)}
                            placeholder={t('remoteHosts.remotePathPlaceholder')}
                            className="input-base rounded-lg px-2 py-1 text-xs font-mono flex-1 min-w-[160px]"
                          />
                          <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" disabled={bindingRemote} onClick={() => void handleBindRemoteHost()}>
                            {bindingRemote ? t('common.loading') : t('common.confirm')}
                          </GlassButton>
                        </>
                      )}
                    </div>
                  )}
                </div>
              )}

              {/* Detail Tabs */}
              <div className="flex flex-wrap items-center gap-1.5 border-b pb-2" style={{ borderColor: 'var(--border-base)' }}>
                {([
                  { key: 'core', label: t('personas.tabCore'), Icon: BookOpen },
                  { key: 'memory', label: `${t('personas.tabMemory')} (${detail.memoryCount})`, Icon: Brain },
                  { key: 'skills', label: `${t('personas.tabSkills')} (${detail.skillCount})`, Icon: Layers },
                  { key: 'secret', label: `${t('personas.tabSecrets')} (${detail.secretCount})`, Icon: Shield },
                  { key: 'conflicts', label: `${t('personas.tabConflicts')} (${detail.conflictCount})`, Icon: AlertTriangle },
                ] as const).map(tab => {
                  const active = detailTab === tab.key
                  return (
                    <button
                      key={tab.key}
                      type="button"
                      onClick={() => {
                        setDetailTab(tab.key)
                        if (tab.key === 'core' || tab.key === 'memory' || tab.key === 'secret') {
                          const first = detail.files.find(f =>
                            tab.key === 'core' ? (f.group === 'core' || f.group === 'other') : f.group === tab.key,
                          )
                          if (first && !first.locked) {
                            void loadFileContent(detail.id, first.relPath)
                          } else {
                            setSelectedFile(first?.relPath ?? '')
                            setFileContent('')
                            setFileError(first?.locked ? t('personas.secretLockedBanner') : '')
                          }
                        }
                      }}
                      className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-medium transition-colors cursor-pointer"
                      style={{
                        background: active ? 'var(--accent-glow)' : 'transparent',
                        color: active ? 'var(--accent-primary)' : 'var(--text-secondary)',
                      }}
                    >
                      <tab.Icon size={13} />
                      {tab.label}
                    </button>
                  )
                })}
              </div>

              {/* Tab Body: Core / Memory / Secret File Editor */}
              {(detailTab === 'core' || detailTab === 'memory' || detailTab === 'secret') && (
                <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 overflow-hidden md:grid-cols-[15rem_1fr]">
                  <div className="flex min-h-0 flex-col gap-2 overflow-y-auto rounded-xl p-2"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}>
                    {detailTab === 'memory' && (
                      <form onSubmit={handleCreateMemoryFile} className="flex gap-1.5 pb-1">
                        <input
                          value={newMemoryPath}
                          onChange={e => setNewMemoryPath(e.target.value)}
                          placeholder={t('personas.newMemoryPlaceholder')}
                          className="min-w-0 flex-1 rounded-md px-2 py-1 font-mono text-[11px] outline-none"
                          style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                        />
                        <GlassButton type="submit" size="sm" disabled={addingMemory} icon={<Plus size={12} />} />
                      </form>
                    )}
                    {tabFiles.length === 0 ? (
                      <p className="p-3 text-center text-xs" style={{ color: 'var(--text-muted)' }}>{t('personas.noFilesInTab')}</p>
                    ) : (
                      tabFiles.map(f => {
                        const active = selectedFile === f.relPath
                        return (
                          <div
                            key={f.relPath}
                            onClick={() => {
                              if (f.locked) {
                                setSelectedFile(f.relPath)
                                setFileContent('')
                                setFileError(t('personas.secretLockedBanner'))
                              } else {
                                void loadFileContent(detail.id, f.relPath)
                              }
                            }}
                            className="flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-xs cursor-pointer"
                            style={{
                              background: active ? 'var(--accent-glow)' : 'transparent',
                              color: active ? 'var(--accent-primary)' : 'var(--text-primary)',
                            }}
                          >
                            <span className="flex items-center gap-1.5 min-w-0 truncate font-mono text-[11px]">
                              {f.encrypted ? <Lock size={11} /> : <FileCode2 size={11} />}
                              <span className="truncate">{f.relPath}</span>
                            </span>
                            {detailTab === 'memory' && f.relPath !== 'MEMORY.md' && (
                              <button
                                type="button"
                                onClick={e => { e.stopPropagation(); void handleDeleteFile(f.relPath) }}
                                className="opacity-60 hover:opacity-100 cursor-pointer"
                              >
                                <Trash2 size={11} />
                              </button>
                            )}
                          </div>
                        )
                      })
                    )}
                  </div>

                  <div className="flex min-h-[20rem] flex-col gap-2 overflow-hidden rounded-xl p-3"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}>
                    {selectedFile ? (
                      <>
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-xs font-medium" style={{ color: 'var(--text-primary)' }}>
                            {selectedFile}
                          </span>
                          {!fileError && (
                            <GlassButton
                              size="sm"
                              material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
                              disabled={!fileDirty || fileSaving}
                              onClick={() => void handleSaveFile()}
                              icon={<Save size={12} />}
                            >
                              {fileSaving ? t('common.saving') : t('personas.saveFile')}
                            </GlassButton>
                          )}
                        </div>
                        {fileLoading ? (
                          <div className="flex flex-1 items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
                            {t('common.loading')}
                          </div>
                        ) : fileError ? (
                          <div className="flex flex-1 flex-col items-center justify-center gap-3 text-center text-xs" style={{ color: 'var(--color-warning)' }}>
                            <Lock size={24} />
                            <p>{fileError}</p>
                            {!vaultStatus.unlocked && (
                              <GlassButton
                                size="sm"
                                material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
                                onClick={() => openVaultDialog(vaultStatus.initialized ? 'unlock' : 'init')}
                              >
                                {vaultStatus.initialized ? t('vault.actionUnlock') : t('vault.actionInit')}
                              </GlassButton>
                            )}
                          </div>
                        ) : (
                          <textarea
                            value={fileContent}
                            onChange={e => { setFileContent(e.target.value); setFileDirty(true) }}
                            spellCheck={false}
                            className="min-h-0 flex-1 resize-none rounded-lg p-3 font-mono text-xs leading-relaxed outline-none"
                            style={{
                              background: 'var(--bg-elevated)',
                              border: '1px solid var(--border-base)',
                              color: 'var(--text-primary)',
                            }}
                          />
                        )}
                      </>
                    ) : (
                      <div className="flex flex-1 items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
                        {t('personas.noFilesInTab')}
                      </div>
                    )}
                  </div>
                </div>
              )}

              {/* Tab Body: Scoped Skills */}
              {detailTab === 'skills' && (
                <div className="flex min-h-[18rem] flex-1 flex-col gap-3 overflow-y-auto">
                  <div className="flex items-center justify-between">
                    <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                      {t('personas.addSkillDesc')}
                    </p>
                    <GlassButton size="sm" material="tinted" className="bg-[var(--btn-primary-bg)] text-white" onClick={() => void handleOpenSkillPicker()} icon={<Plus size={13} />}>
                      {t('personas.addSkillFromLib')}
                    </GlassButton>
                  </div>
                  {detail.skills.length === 0 ? (
                    <div className="flex flex-1 items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
                      {t('personas.noSkills')}
                    </div>
                  ) : (
                    <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
                      {detail.skills.map(sk => (
                        <div
                          key={sk.name}
                          className="flex items-start justify-between gap-2 rounded-xl p-3"
                          style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                        >
                          <div className="min-w-0">
                            <p className="truncate text-sm font-medium" style={{ color: 'var(--text-primary)' }}>{sk.name}</p>
                            <p className="mt-0.5 text-xs line-clamp-2" style={{ color: 'var(--text-muted)' }}>
                              {sk.description || sk.relDir}
                            </p>
                          </div>
                          <GlassButton
                            size="sm"
                            material="clear"
                            title={t('personas.removeSkill')}
                            onClick={() => void handleRemoveSkill(sk.name)}
                            icon={<Trash2 size={13} />}
                          />
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {/* Tab Body: Three-Way Conflicts */}
              {detailTab === 'conflicts' && (
                <div className="flex min-h-[20rem] flex-1 flex-col gap-3 overflow-y-auto">
                  {detail.conflicts.length === 0 ? (
                    <div className="flex flex-1 items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
                      {t('personas.noConflicts')}
                    </div>
                  ) : (
                    <>
                      <div className="flex flex-wrap gap-1.5">
                        {detail.conflicts.map(c => (
                          <button
                            key={c.relPath}
                            type="button"
                            onClick={() => {
                              setSelectedConflict(c.relPath)
                              setMergeDraft(c.localContent || c.mirrorContent || '')
                            }}
                            className="rounded-lg px-2.5 py-1 font-mono text-xs cursor-pointer"
                            style={{
                              background: activeConflict?.relPath === c.relPath ? 'rgba(248,113,113,0.16)' : 'var(--bg-surface)',
                              color: activeConflict?.relPath === c.relPath ? 'var(--color-error)' : 'var(--text-secondary)',
                              border: '1px solid var(--border-base)',
                            }}
                          >
                            {c.relPath}
                          </button>
                        ))}
                      </div>

                      {activeConflict && (
                        activeConflict.locked ? (
                          <div className="flex flex-1 flex-col items-center justify-center gap-3 text-xs" style={{ color: 'var(--color-warning)' }}>
                            <Lock size={22} />
                            <p>{t('personas.secretLockedBanner')}</p>
                            <GlassButton
                              size="sm"
                              material="tinted"
                              className="bg-[var(--btn-primary-bg)] text-white"
                              onClick={() => openVaultDialog(vaultStatus.initialized ? 'unlock' : 'init')}
                            >
                              {vaultStatus.initialized ? t('vault.actionUnlock') : t('vault.actionInit')}
                            </GlassButton>
                          </div>
                        ) : (
                          <div className="flex flex-col gap-3">
                            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                              <div className="flex flex-col gap-1">
                                <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>
                                  {t('personas.conflictLocal')}
                                </span>
                                <pre
                                  className="h-44 overflow-auto rounded-lg p-2.5 font-mono text-[11px] whitespace-pre-wrap"
                                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                                >
                                  {activeConflict.localExists ? activeConflict.localContent : t('common.emptyContent')}
                                </pre>
                              </div>
                              <div className="flex flex-col gap-1">
                                <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>
                                  {t('personas.conflictMirror')}
                                </span>
                                <pre
                                  className="h-44 overflow-auto rounded-lg p-2.5 font-mono text-[11px] whitespace-pre-wrap"
                                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                                >
                                  {activeConflict.mirrorExists ? activeConflict.mirrorContent : t('common.emptyContent')}
                                </pre>
                              </div>
                            </div>

                            <div className="flex flex-col gap-1">
                              <span className="text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>
                                {t('personas.conflictMergeLabel')}
                              </span>
                              <textarea
                                value={mergeDraft}
                                onChange={e => setMergeDraft(e.target.value)}
                                spellCheck={false}
                                className="h-36 resize-none rounded-lg p-2.5 font-mono text-xs outline-none"
                                style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                              />
                            </div>

                            <div className="flex flex-wrap items-center justify-end gap-2">
                              <GlassButton
                                size="sm"
                                disabled={resolvingConflict}
                                onClick={() => void handleResolveConflict(activeConflict, 'keep_local')}
                              >
                                {t('personas.conflictKeepLocal')}
                              </GlassButton>
                              <GlassButton
                                size="sm"
                                disabled={resolvingConflict}
                                onClick={() => void handleResolveConflict(activeConflict, 'use_mirror')}
                              >
                                {t('personas.conflictUseMirror')}
                              </GlassButton>
                              <GlassButton
                                size="sm"
                                material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
                                disabled={resolvingConflict}
                                onClick={() => void handleResolveConflict(activeConflict, 'manual_merge')}
                              >
                                {t('personas.conflictSaveMerge')}
                              </GlassButton>
                            </div>
                          </div>
                        )
                      )}
                    </>
                  )}
                </div>
              )}
            </div>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Add Library Skills Picker Dialog */}
      <GlassDialog open={skillPickerOpen} onOpenChange={setSkillPickerOpen}>
        <GlassDialogContent className="w-[min(32rem,calc(100%-2rem))]">
          <GlassDialogTitle>{t('personas.addSkillTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('personas.addSkillDesc')}</GlassDialogDescription>
          <div className="flex max-h-72 flex-col gap-1.5 overflow-y-auto">
            {librarySkills.length === 0 ? (
              <p className="py-6 text-center text-xs" style={{ color: 'var(--text-muted)' }}>{t('dashboard.empty')}</p>
            ) : (
              librarySkills.map(sk => {
                const checked = selectedSkillIDs.includes(sk.id)
                return (
                  <label
                    key={sk.id}
                    className="flex items-center justify-between gap-2 rounded-lg px-3 py-2 text-xs cursor-pointer"
                    style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={e => {
                          if (e.target.checked) {
                            setSelectedSkillIDs(prev => [...prev, sk.id])
                          } else {
                            setSelectedSkillIDs(prev => prev.filter(id => id !== sk.id))
                          }
                        }}
                      />
                      <span className="truncate font-medium" style={{ color: 'var(--text-primary)' }}>{sk.name}</span>
                    </span>
                    <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>{sk.category}</span>
                  </label>
                )
              })
            )}
          </div>
          <GlassDialogFooter>
            <GlassButton size="sm" onClick={() => setSkillPickerOpen(false)}>{t('common.cancel')}</GlassButton>
            <GlassButton
              size="sm"
              material="tinted" className="bg-[var(--btn-primary-bg)] text-white"
              disabled={selectedSkillIDs.length === 0 || addingSkills}
              onClick={() => void handleAddSkillsFromLibrary()}
            >
              {addingSkills ? t('common.saving') : `${t('common.add')} (${selectedSkillIDs.length})`}
            </GlassButton>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

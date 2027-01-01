import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { register, shell } from '../lib/shell'
import {
  ListStarRepoGroups,
  CreateStarRepoGroup,
  RenameStarRepoGroup,
  DeleteStarRepoGroup,
  MoveStarRepoSubGroup,
  ListStarredReposByKind,
  AddStarredRepoByKind,
  AddStarredRepoWithCredentialsByKind,
  RemoveStarredRepoByKind,
  UpdateStarredRepo,
  UpdateStarredReposByKind,
  ListAllStarSkills,
  ListRepoStarSkills,
  ImportStarSkills,
  ListCategories,
  ListAllStarSubagents,
  ListRepoStarSubagents,
  ReadStarSubagentFile,
  ImportStarSubagents,
  ListSubagentCategories,
  ListAllStarMCPServers,
  ListRepoStarMCPServers,
  ImportStarMCPServers,
  ListAllStarHooks,
  ListRepoStarHooks,
  ImportStarHooks,
  type StarHookEntry,
  type StarRepoGroup,
  type StarRepoItem,
} from '../lib/backend'
import {
  Star, RefreshCw, Plus, Trash2, LayoutGrid, Folder,
  ChevronLeft, CheckSquare, Download, AlertCircle, ExternalLink, Lock, KeyRound,
  Package, Bot, Plug, Terminal, Globe, Bookmark, FileText, FolderInput,
  MoreHorizontal, Pencil, Search, Webhook,
} from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogIcon,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import {
  GlassMenu,
  GlassMenuContent,
  GlassMenuItem,
  GlassMenuTrigger,
} from '@/components/liquid-glass/glass-menu'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
import { toast } from '@/components/liquid-glass/glass-toast'
import SyncSkillCard from '../components/SyncSkillCard'
import SkillListControls from '../components/SkillListControls'
import StarRepoSubGroupPanel from '../components/StarRepoSubGroupPanel'
import StarRepoNoteDrawer from '../components/StarRepoNoteDrawer'
import { useLanguage } from '../contexts/LanguageContext'
import { useSkillStatusVisibility } from '../contexts/SkillStatusVisibilityContext'
import { SkillSortOrder, filterAndSortSkills } from '../lib/skillList'
import { stripMarkdownToPlainText } from '../lib/memoryMarkdown'
import {
  UNCATEGORIZED_SUBGROUP,
  buildImportMCPPayload,
  buildStarredRepoPath,
  countStarReposBySubGroup,
  filterStarItemsByVisibleRepos,
  filterStarReposBySearch,
  filterStarReposBySubGroup,
  getStarredRepoListState,
  isBuiltinStarRepoKind,
  mcpCandidateSelectionKey,
  resolveStarredRouteParams,
  type StarRepoKind,
} from '../lib/starredRepoListState'
import { readListCache, loadListData } from '../lib/listDataCache'

const starredGroupsCacheKey = 'starred.groups'
const starredReposCacheKey = (kind: StarRepoKind) => `starred.repos.${kind}`
const starredItemsCacheKey = (kind: StarRepoKind) => `starred.items.${kind}`
const starredRepoItemsCacheKey = (kind: StarRepoKind, repoURL: string) => `starred.repoItems.${kind}.${repoURL}`

const defaultBuiltinGroups: StarRepoGroup[] = [
  { id: 'skill', builtin: true },
  { id: 'subagent', builtin: true },
  { id: 'mcp', builtin: true },
  { id: 'hook', builtin: true },
]

const uncategorizedSelectValue = '__none__'

type StarSubagentItem = {
  name: string
  displayName?: string
  description?: string
  category: string
  color?: string
  emoji?: string
  vibe?: string
  path: string
  subPath: string
  repoUrl: string
  repoName: string
  source: string
  imported?: boolean
  installedAgents?: string[]
}

type StarMCPItem = {
  id: string
  name: string
  description?: string
  transport: string
  command?: string
  args?: string[]
  env?: Record<string, string>
  secretEnvKeys?: string[]
  url?: string
  headers?: Record<string, string>
  secretHeaderKeys?: string[]
  path: string
  subPath: string
  repoUrl: string
  repoName: string
  source: string
  imported?: boolean
  pushedAgents?: string[]
}

const keepRepoCategoryValue = '__keep_repo_category__'

export default function StarredRepos() {
  const { t } = useLanguage()
  const params = useParams<{ kind?: string; repoEncoded?: string }>()
  const navigate = useNavigate()
  const { kind, currentRepo: rawCurrentRepo } = useMemo(
    () => resolveStarredRouteParams(params),
    [params.kind, params.repoEncoded],
  )
  const isBuiltin = isBuiltinStarRepoKind(kind)
  const currentRepo = isBuiltin ? rawCurrentRepo : null

  const initialGroupsCache = readListCache<StarRepoGroup[]>(starredGroupsCacheKey)
  const initialReposCache = readListCache<StarRepoItem[]>(starredReposCacheKey(kind))
  const initialItemsCache = isBuiltin ? readListCache<any[]>(starredItemsCacheKey(kind)) : []
  const initialRepoItemsCache = currentRepo ? readListCache<any[]>(starredRepoItemsCacheKey(kind, currentRepo)) : undefined

  const [groups, setGroups] = useState<StarRepoGroup[]>(initialGroupsCache ?? defaultBuiltinGroups)
  const [groupsLoaded, setGroupsLoaded] = useState(Boolean(initialGroupsCache))
  const [repos, setRepos] = useState<StarRepoItem[]>(initialReposCache ?? [])
  const [repoItems, setRepoItems] = useState<any[]>(initialRepoItemsCache ?? [])
  const [allItems, setAllItems] = useState<any[]>(initialItemsCache ?? [])
  const [reposLoading, setReposLoading] = useState(!initialReposCache)
  const [allItemsLoading, setAllItemsLoading] = useState(isBuiltin && !initialItemsCache)
  const [repoItemsLoading, setRepoItemsLoading] = useState(() => !!currentRepo && !initialRepoItemsCache)
  const [view, setView] = useState<'folder' | 'flat'>('folder')
  const [syncing, setSyncing] = useState(false)
  const [updatingRepoURLs, setUpdatingRepoURLs] = useState<Set<string>>(new Set())

  // Subgroup filter & drag state
  const [selectedSubGroup, setSelectedSubGroup] = useState<string | null>(null)
  const [draggingRepoURL, setDraggingRepoURL] = useState<string | null>(null)
  const [repoSearch, setRepoSearch] = useState('')

  // Note drawer state
  const [noteRepoURL, setNoteRepoURL] = useState<string | null>(null)

  // Custom group dialogs
  const [showCreateGroup, setShowCreateGroup] = useState(false)
  const [groupNameInput, setGroupNameInput] = useState('')
  const [groupSaving, setGroupSaving] = useState(false)
  const [groupError, setGroupError] = useState('')
  const [showRenameGroup, setShowRenameGroup] = useState(false)
  const [renameGroupInput, setRenameGroupInput] = useState('')
  const [showDeleteGroup, setShowDeleteGroup] = useState(false)
  const [deletingGroup, setDeletingGroup] = useState(false)

  // Add repo dialogs
  const [addUrl, setAddUrl] = useState('')
  const [addSubGroup, setAddSubGroup] = useState('')
  const [addNote, setAddNote] = useState('')
  const [showAdd, setShowAdd] = useState(false)
  const [adding, setAdding] = useState(false)
  const [addError, setAddError] = useState('')
  const [showHttpAuthDialog, setShowHttpAuthDialog] = useState(false)
  const [showSshErrorDialog, setShowSshErrorDialog] = useState(false)
  const [authUrl, setAuthUrl] = useState('')
  const [authUsername, setAuthUsername] = useState('')
  const [authPassword, setAuthPassword] = useState('')
  const [authError, setAuthError] = useState('')
  const [authAdding, setAuthAdding] = useState(false)

  // Selection & import state
  const [selectMode, setSelectMode] = useState(false)
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set())
  const [skillCategories, setSkillCategories] = useState<string[]>([])
  const [subagentCategories, setSubagentCategories] = useState<string[]>([])
  const [importSkillCategory, setImportSkillCategory] = useState('')
  const [importSubagentCategory, setImportSubagentCategory] = useState(keepRepoCategoryValue)
  const [importOverwrite, setImportOverwrite] = useState(false)
  const [showImportDialog, setShowImportDialog] = useState(false)
  const [importing, setImporting] = useState(false)

  // Detail preview dialogs (subagent, mcp & hook)
  const [detailSubagent, setDetailSubagent] = useState<StarSubagentItem | null>(null)
  const [detailSubagentContent, setDetailSubagentContent] = useState('')
  const [detailSubagentLoading, setDetailSubagentLoading] = useState(false)
  const [detailMCP, setDetailMCP] = useState<StarMCPItem | null>(null)
  const [detailHook, setDetailHook] = useState<StarHookEntry | null>(null)
  const [detailHookOverwrite, setDetailHookOverwrite] = useState(false)
  const [singleImporting, setSingleImporting] = useState(false)

  // Search & sort for scanned items
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')

  const currentGroup = useMemo(
    () => groups.find(g => g.id === kind) ?? null,
    [groups, kind],
  )
  const currentSubGroups = currentGroup?.subGroups ?? []

  // If route points to a deleted custom group, fall back to built-in skill group
  useEffect(() => {
    if (!groupsLoaded) return
    if (!groups.some(g => g.id === kind)) {
      navigate(buildStarredRepoPath('skill'), { replace: true })
    }
  }, [groups, groupsLoaded, kind, navigate])

  // Clear subgroup selection if it was deleted
  useEffect(() => {
    if (selectedSubGroup === null || selectedSubGroup === UNCATEGORIZED_SUBGROUP) return
    const exists = currentSubGroups.some(s => s.toLowerCase() === selectedSubGroup.toLowerCase())
    if (!exists) {
      setSelectedSubGroup(null)
    }
  }, [currentSubGroups, selectedSubGroup])

  const loadGroups = useCallback(async () => {
    try {
      const { data, stale } = await loadListData(starredGroupsCacheKey, () => ListStarRepoGroups())
      if (!stale && data && data.length > 0) {
        setGroups(data)
      }
      setGroupsLoaded(true)
    } catch {
      setGroupsLoaded(true)
    }
  }, [])

  useEffect(() => {
    void loadGroups()
  }, [loadGroups])

  const getItemKey = useCallback((item: any): string => {
    if (kind === 'mcp' || kind === 'hook') {
      return mcpCandidateSelectionKey({ repoUrl: String(item?.repoUrl ?? ''), id: String(item?.id ?? '') })
    }
    return String(item?.path ?? '')
  }, [kind])

  const fetchAllItemsByKind = useCallback(async (targetKind: StarRepoKind) => {
    if (!isBuiltinStarRepoKind(targetKind)) return []
    if (targetKind === 'subagent') return (await ListAllStarSubagents()) ?? []
    if (targetKind === 'mcp') return (await ListAllStarMCPServers()) ?? []
    if (targetKind === 'hook') return (await ListAllStarHooks()) ?? []
    return (await ListAllStarSkills()) ?? []
  }, [])

  const fetchRepoItemsByKind = useCallback(async (targetKind: StarRepoKind, repoURL: string) => {
    if (!isBuiltinStarRepoKind(targetKind)) return []
    if (targetKind === 'subagent') return (await ListRepoStarSubagents(repoURL)) ?? []
    if (targetKind === 'mcp') return (await ListRepoStarMCPServers(repoURL)) ?? []
    if (targetKind === 'hook') return (await ListRepoStarHooks(repoURL)) ?? []
    return (await ListRepoStarSkills(repoURL)) ?? []
  }, [])

  const loadRepos = useCallback(async (targetKind: StarRepoKind = kind) => {
    try {
      const { data, stale } = await loadListData(starredReposCacheKey(targetKind), () => ListStarredReposByKind(targetKind))
      if (!stale) setRepos(data ?? [])
    } catch { /* keep the last known repos on a failed refresh */ }
  }, [kind])

  const loadAllItems = useCallback(async (targetKind: StarRepoKind = kind) => {
    if (!isBuiltinStarRepoKind(targetKind)) {
      setAllItems([])
      return
    }
    try {
      const { data, stale } = await loadListData(starredItemsCacheKey(targetKind), () => fetchAllItemsByKind(targetKind))
      if (!stale) setAllItems(data ?? [])
    } catch { /* keep the last known items on a failed refresh */ }
  }, [fetchAllItemsByKind, kind])

  const loadRepoItems = useCallback(async (repoURL: string, targetKind: StarRepoKind = kind) => {
    if (!isBuiltinStarRepoKind(targetKind)) {
      setRepoItems([])
      return
    }
    try {
      const { data, stale } = await loadListData(starredRepoItemsCacheKey(targetKind, repoURL), () => fetchRepoItemsByKind(targetKind, repoURL))
      if (!stale) setRepoItems(data ?? [])
    } catch { /* keep the last known repo items on a failed refresh */ }
  }, [fetchRepoItemsByKind, kind])

  const loadCategories = useCallback(async () => {
    const [sCats, aCats] = await Promise.all([
      ListCategories().catch(() => []),
      ListSubagentCategories().catch(() => []),
    ])
    const nextSkillCats = (sCats ?? []) as string[]
    setSkillCategories(nextSkillCats)
    setImportSkillCategory(prev => prev && nextSkillCats.includes(prev) ? prev : (nextSkillCats[0] ?? 'Default'))
    setSubagentCategories((aCats ?? []) as string[])
  }, [])

  useEffect(() => {
    void loadCategories()
  }, [loadCategories])

  useLayoutEffect(() => {
    let active = true
    const builtin = isBuiltinStarRepoKind(kind)
    const cachedRepos = readListCache<StarRepoItem[]>(starredReposCacheKey(kind))
    const cachedItems = builtin ? readListCache<any[]>(starredItemsCacheKey(kind)) : []
    setRepos(cachedRepos ?? [])
    setAllItems(cachedItems ?? [])
    setReposLoading(!cachedRepos)
    setAllItemsLoading(builtin && !cachedItems)
    setSelectMode(false)
    setSelectedKeys(new Set())
    setSelectedSubGroup(null)
    setRepoSearch('')
    setNoteRepoURL(null)
    if (!builtin) {
      setView('folder')
    }

    void loadListData(starredReposCacheKey(kind), () => ListStarredReposByKind(kind))
      .then(({ data, stale }) => { if (active && !stale) setRepos(data ?? []) })
      .catch(() => { /* keep cached repos */ })
      .finally(() => { if (active) setReposLoading(false) })

    if (builtin) {
      void loadListData(starredItemsCacheKey(kind), () => fetchAllItemsByKind(kind))
        .then(({ data, stale }) => { if (active && !stale) setAllItems(data ?? []) })
        .catch(() => { /* keep cached items */ })
        .finally(() => { if (active) setAllItemsLoading(false) })
    } else {
      setAllItemsLoading(false)
    }

    return () => {
      active = false
    }
  }, [kind, fetchAllItemsByKind])

  useEffect(() => {
    const off1 = register('star.sync.progress', () => {
      void loadRepos(kind)
    })
    const off2 = register('star.sync.done', () => {
      void loadRepos(kind)
      if (isBuiltin) {
        void loadAllItems(kind)
        if (currentRepo) {
          void loadRepoItems(currentRepo, kind)
        }
      }
      setSyncing(false)
    })
    return () => { off1?.(); off2?.() }
  }, [kind, isBuiltin, currentRepo, loadRepos, loadAllItems, loadRepoItems])

  useLayoutEffect(() => {
    if (!currentRepo || !isBuiltin) {
      setRepoItemsLoading(false)
      setRepoItems([])
      return
    }

    let active = true
    const cachedRepoItems = readListCache<any[]>(starredRepoItemsCacheKey(kind, currentRepo))
    if (cachedRepoItems) setRepoItems(cachedRepoItems)
    setRepoItemsLoading(!cachedRepoItems)
    loadListData(starredRepoItemsCacheKey(kind, currentRepo), () => fetchRepoItemsByKind(kind, currentRepo))
      .then(({ data, stale }) => {
        if (active && !stale) setRepoItems(data ?? [])
      })
      .catch(() => { /* keep cached repo items */ })
      .finally(() => {
        if (active) setRepoItemsLoading(false)
      })

    return () => {
      active = false
    }
  }, [kind, isBuiltin, currentRepo, fetchRepoItemsByKind])

  const handleKindChange = (nextKind: StarRepoKind) => {
    if (nextKind === kind && !currentRepo) return
    setSearch('')
    setSelectMode(false)
    setSelectedKeys(new Set())
    setNoteRepoURL(null)
    navigate(buildStarredRepoPath(nextKind))
  }

  const openAddDialog = () => {
    setAddUrl('')
    setAddNote('')
    setAddError('')
    const defaultSub =
      selectedSubGroup && selectedSubGroup !== UNCATEGORIZED_SUBGROUP
        ? selectedSubGroup
        : ''
    setAddSubGroup(defaultSub)
    setShowAdd(true)
  }

  const handleCreateGroup = async () => {
    const trimmed = groupNameInput.trim()
    if (!trimmed) return
    setGroupSaving(true)
    setGroupError('')
    try {
      const created = await CreateStarRepoGroup(trimmed)
      await loadGroups()
      setShowCreateGroup(false)
      setGroupNameInput('')
      toast.success(t('starred.groupCreated', { name: created?.name ?? trimmed }))
      if (created?.id) {
        navigate(buildStarredRepoPath(created.id))
      }
    } catch (e: any) {
      setGroupError(String(e?.message ?? e))
    } finally {
      setGroupSaving(false)
    }
  }

  const handleRenameGroup = async () => {
    if (!currentGroup || currentGroup.builtin) return
    const trimmed = renameGroupInput.trim()
    if (!trimmed) return
    setGroupSaving(true)
    setGroupError('')
    try {
      const updated = await RenameStarRepoGroup(currentGroup.id, trimmed)
      await loadGroups()
      setShowRenameGroup(false)
      setRenameGroupInput('')
      toast.success(t('starred.groupRenamed', { name: updated?.name ?? trimmed }))
    } catch (e: any) {
      setGroupError(String(e?.message ?? e))
    } finally {
      setGroupSaving(false)
    }
  }

  const handleDeleteGroup = async () => {
    if (!currentGroup || currentGroup.builtin) return
    const deletedName = currentGroup.name || currentGroup.id
    setDeletingGroup(true)
    try {
      await DeleteStarRepoGroup(currentGroup.id)
      await loadGroups()
      setShowDeleteGroup(false)
      setNoteRepoURL(null)
      toast.success(t('starred.groupDeleted', { name: deletedName }))
      navigate(buildStarredRepoPath('skill'))
    } catch (e: any) {
      toast.error(t('starred.groupOpFailed', { error: String(e?.message ?? e) }))
    } finally {
      setDeletingGroup(false)
    }
  }

  const handleAddRepo = async () => {
    setAdding(true)
    setAddError('')
    try {
      await AddStarredRepoByKind(kind, addUrl, addSubGroup, addNote)
      setShowAdd(false)
      setAddUrl('')
      setAddNote('')
      await Promise.all([loadRepos(kind), ...(isBuiltin ? [loadAllItems(kind)] : [])])
    } catch (e: any) {
      const msg = String(e?.message ?? e ?? t('starred.addFailed'))
      if (msg.startsWith('AUTH_SSH:')) {
        setShowAdd(false)
        setShowSshErrorDialog(true)
      } else if (msg.startsWith('AUTH_HTTP:')) {
        setAuthUrl(addUrl)
        setAuthUsername('')
        setAuthPassword('')
        setAuthError('')
        setShowHttpAuthDialog(true)
      } else {
        setAddError(msg)
      }
    } finally {
      setAdding(false)
    }
  }

  const handleAuthRetry = async () => {
    setAuthAdding(true)
    setAuthError('')
    try {
      await AddStarredRepoWithCredentialsByKind(kind, authUrl, authUsername, authPassword, addSubGroup, addNote)
      setShowHttpAuthDialog(false)
      setShowAdd(false)
      setAddUrl('')
      setAddNote('')
      await Promise.all([loadRepos(kind), ...(isBuiltin ? [loadAllItems(kind)] : [])])
    } catch (e: any) {
      setAuthError(String(e?.message ?? e ?? t('starred.authFailed')))
    } finally {
      setAuthAdding(false)
    }
  }

  const handleUpdateAll = async () => {
    if (!isBuiltin) return
    setSyncing(true)
    try {
      await UpdateStarredReposByKind(kind)
    } finally {
      setSyncing(false)
      await Promise.all([
        loadRepos(kind),
        loadAllItems(kind),
        ...(currentRepo ? [loadRepoItems(currentRepo, kind)] : []),
      ])
    }
  }

  const handleUpdateOne = async (url: string) => {
    if (!isBuiltin) return
    setUpdatingRepoURLs(prev => {
      const next = new Set(prev)
      next.add(url)
      return next
    })
    try {
      await UpdateStarredRepo(url)
      await Promise.all([
        loadRepos(kind),
        loadAllItems(kind),
        ...(currentRepo ? [loadRepoItems(currentRepo, kind)] : []),
      ])
    } finally {
      setUpdatingRepoURLs(prev => {
        const next = new Set(prev)
        next.delete(url)
        return next
      })
    }
  }

  const handleRemove = async (url: string) => {
    await RemoveStarredRepoByKind(kind, url)
    if (noteRepoURL === url) {
      setNoteRepoURL(null)
    }
    await Promise.all([loadRepos(kind), ...(isBuiltin ? [loadAllItems(kind)] : [])])
  }

  const handleMoveSubGroup = async (repoURL: string, targetSubGroup: string) => {
    try {
      await MoveStarRepoSubGroup(kind, repoURL, targetSubGroup)
      toast.success(t('starred.repoMoved', {
        subGroup: targetSubGroup || t('starred.subGroupUncategorized'),
      }))
      await loadRepos(kind)
    } catch (e: any) {
      toast.error(t('starred.repoMoveFailed', { error: String(e?.message ?? e) }))
    }
  }

  const toggleSelectKey = (key: string) => {
    setSelectedKeys(prev => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })
  }

  const toggleSelectAll = (items: any[]) => {
    if (selectedKeys.size === items.length) setSelectedKeys(new Set())
    else setSelectedKeys(new Set(items.map(getItemKey)))
  }

  const getSearchableName = useCallback((item: any): string => {
    if (kind === 'subagent') {
      return [item?.displayName, item?.name, item?.description, item?.category].filter(Boolean).join(' ')
    }
    if (kind === 'mcp') {
      return [item?.name, item?.description, item?.command, item?.url, item?.subPath].filter(Boolean).join(' ')
    }
    if (kind === 'hook') {
      return [item?.name, item?.description, item?.event, item?.command, item?.url, item?.subPath].filter(Boolean).join(' ')
    }
    return String(item?.name ?? '')
  }, [kind])

  const subGroupCounts = useMemo(() => countStarReposBySubGroup(repos), [repos])

  const subGroupFilteredRepos = useMemo(
    () => filterStarReposBySubGroup(repos, selectedSubGroup),
    [repos, selectedSubGroup],
  )

  const visibleRepos = useMemo(
    () => filterStarReposBySearch(subGroupFilteredRepos, repoSearch),
    [subGroupFilteredRepos, repoSearch],
  )

  const subGroupFilteredAllItems = useMemo(
    () => filterStarItemsByVisibleRepos(allItems, subGroupFilteredRepos, selectedSubGroup !== null),
    [allItems, subGroupFilteredRepos, selectedSubGroup],
  )

  const filteredRepoItems = useMemo(
    () => filterAndSortSkills(repoItems, search, sortOrder, getSearchableName),
    [repoItems, search, sortOrder, getSearchableName],
  )

  const filteredAllItems = useMemo(
    () => filterAndSortSkills(subGroupFilteredAllItems, search, sortOrder, getSearchableName),
    [subGroupFilteredAllItems, search, sortOrder, getSearchableName],
  )

  const itemGridVisible = isBuiltin && (!!currentRepo || view === 'flat')
  const visibleItems = currentRepo ? filteredRepoItems : filteredAllItems
  const itemsLoading = currentRepo ? repoItemsLoading : view === 'flat' ? allItemsLoading : false

  const activeNoteRepo = useMemo(
    () => (noteRepoURL ? repos.find(r => r.url === noteRepoURL) ?? null : null),
    [repos, noteRepoURL],
  )

  const currentRepoObj = useMemo(
    () => (currentRepo ? repos.find(r => r.url === currentRepo) ?? null : null),
    [repos, currentRepo],
  )

  const repoItemCounts = useMemo(() => {
    const counts = new Map<string, number>()
    for (const item of allItems) {
      const repoURL = String(item?.repoUrl ?? '')
      if (!repoURL) continue
      counts.set(repoURL, (counts.get(repoURL) ?? 0) + 1)
    }
    return counts
  }, [allItems])

  useEffect(() => {
    if (!selectMode || !itemGridVisible) return
    const visibleKeySet = new Set(visibleItems.map(getItemKey))
    setSelectedKeys(prev => {
      const next = new Set([...prev].filter(k => visibleKeySet.has(k)))
      return next.size === prev.size ? prev : next
    })
  }, [selectMode, itemGridVisible, visibleItems, getItemKey])

  useEffect(() => {
    if (!itemGridVisible && selectMode) {
      setSelectMode(false)
      setSelectedKeys(new Set())
    }
  }, [itemGridVisible, selectMode])

  const selectedMCPItems = useMemo(() => {
    if (kind !== 'mcp') return []
    return visibleItems.filter((item: StarMCPItem) => selectedKeys.has(getItemKey(item))) as StarMCPItem[]
  }, [kind, visibleItems, selectedKeys, getItemKey])

  const selectedMCPSecretCount = useMemo(
    () => selectedMCPItems.filter(item => (item.secretEnvKeys?.length ?? 0) + (item.secretHeaderKeys?.length ?? 0) > 0).length,
    [selectedMCPItems],
  )

  const notifyImportOutcome = (importedCount: number, skippedCount: number) => {
    if (importedCount > 0 && skippedCount > 0) {
      toast.success(t('starred.importSuccessWithSkipped', { imported: importedCount, skipped: skippedCount }))
    } else if (importedCount > 0) {
      toast.success(t('starred.importSuccess', { imported: importedCount }))
    } else if (skippedCount > 0) {
      toast.info(t('starred.importSkippedAll', { skipped: skippedCount }))
    }
  }

  const refreshAfterImport = async () => {
    if (currentRepo) {
      await Promise.all([loadRepoItems(currentRepo, kind), loadAllItems(kind)])
    } else {
      await loadAllItems(kind)
    }
    if (kind === 'subagent') {
      await loadCategories()
    }
  }

  const handleBatchImport = async () => {
    setImporting(true)
    try {
      if (kind === 'skill') {
        const byRepo = new Map<string, string[]>()
        for (const key of selectedKeys) {
          const sk = visibleItems.find((s: any) => s.path === key)
          if (!sk) continue
          const arr = byRepo.get(sk.repoUrl) ?? []
          arr.push(key)
          byRepo.set(sk.repoUrl, arr)
        }
        let total = 0
        for (const [rURL, paths] of byRepo) {
          await ImportStarSkills(paths, rURL, importSkillCategory)
          total += paths.length
        }
        notifyImportOutcome(total, 0)
      } else if (kind === 'subagent') {
        const byRepo = new Map<string, string[]>()
        for (const key of selectedKeys) {
          const sub = visibleItems.find((s: StarSubagentItem) => s.path === key)
          if (!sub) continue
          const arr = byRepo.get(sub.repoUrl) ?? []
          arr.push(key)
          byRepo.set(sub.repoUrl, arr)
        }
        const catOverride = importSubagentCategory === keepRepoCategoryValue ? '' : importSubagentCategory
        let imported = 0
        let skipped = 0
        for (const [rURL, paths] of byRepo) {
          const res = await ImportStarSubagents(paths, rURL, catOverride, importOverwrite)
          imported += (res?.imported ?? 0) + (res?.updated ?? 0)
          skipped += res?.skipped ?? 0
        }
        notifyImportOutcome(imported, skipped)
      } else if (kind === 'hook') {
        const payload = buildImportMCPPayload(selectedKeys, visibleItems as StarHookEntry[])
        const res = await ImportStarHooks(payload, importOverwrite)
        notifyImportOutcome(res?.imported ?? 0, res?.skipped ?? 0)
      } else {
        const payload = buildImportMCPPayload(selectedKeys, visibleItems as StarMCPItem[])
        const res = await ImportStarMCPServers(payload, importOverwrite)
        notifyImportOutcome(res?.imported ?? 0, res?.skipped ?? 0)
      }

      setShowImportDialog(false)
      setSelectMode(false)
      setSelectedKeys(new Set())
      await refreshAfterImport()
    } catch (e: any) {
      const msg = String(e?.message ?? e ?? t('common.confirm'))
      toast.error(t('starred.importFailed', { error: msg }))
    } finally {
      setImporting(false)
    }
  }

  const openSubagentDetail = async (item: StarSubagentItem) => {
    setDetailSubagent(item)
    setDetailSubagentContent('')
    setDetailSubagentLoading(true)
    try {
      const content = await ReadStarSubagentFile(item.path)
      setDetailSubagentContent(content ?? '')
    } catch {
      setDetailSubagentContent('')
    } finally {
      setDetailSubagentLoading(false)
    }
  }

  const handleSingleImportSubagent = async (item: StarSubagentItem) => {
    setSingleImporting(true)
    try {
      const res = await ImportStarSubagents([item.path], item.repoUrl, '', true)
      notifyImportOutcome((res?.imported ?? 0) + (res?.updated ?? 0), res?.skipped ?? 0)
      setDetailSubagent(null)
      await refreshAfterImport()
    } catch (e: any) {
      toast.error(t('starred.importFailed', { error: String(e?.message ?? e) }))
    } finally {
      setSingleImporting(false)
    }
  }

  const handleSingleImportMCP = async (item: StarMCPItem) => {
    setSingleImporting(true)
    try {
      const res = await ImportStarMCPServers([{ repoUrl: item.repoUrl, candidateId: item.id }], true)
      notifyImportOutcome(res?.imported ?? 0, res?.skipped ?? 0)
      setDetailMCP(null)
      await refreshAfterImport()
    } catch (e: any) {
      toast.error(t('starred.importFailed', { error: String(e?.message ?? e) }))
    } finally {
      setSingleImporting(false)
    }
  }

  const handleSingleImportHook = async (item: StarHookEntry) => {
    setSingleImporting(true)
    try {
      const res = await ImportStarHooks([{ repoUrl: item.repoUrl, candidateId: item.id }], detailHookOverwrite)
      notifyImportOutcome(res?.imported ?? 0, res?.skipped ?? 0)
      setDetailHook(null)
      await refreshAfterImport()
    } catch (e: any) {
      toast.error(t('starred.importFailed', { error: String(e?.message ?? e) }))
    } finally {
      setSingleImporting(false)
    }
  }

  const getGroupDisplayLabel = useCallback((group: StarRepoGroup) => {
    if (group.id === 'skill') return t('starred.tabSkills')
    if (group.id === 'subagent') return t('starred.tabSubagents')
    if (group.id === 'mcp') return t('starred.tabMCP')
    if (group.id === 'hook') return t('starred.tabHooks')
    return group.name || group.id
  }, [t])

  const getGroupIcon = (group: StarRepoGroup) => {
    if (group.id === 'skill') return <Package />
    if (group.id === 'subagent') return <Bot />
    if (group.id === 'mcp') return <Plug />
    if (group.id === 'hook') return <Webhook />
    return <Bookmark />
  }

  const groupTabOptions = useMemo(
    () => groups.map(group => ({
      value: group.id,
      label: getGroupDisplayLabel(group),
      icon: getGroupIcon(group),
    })),
    [groups, getGroupDisplayLabel],
  )

  const kindLabel = currentGroup
    ? getGroupDisplayLabel(currentGroup)
    : kind === 'subagent'
      ? t('starred.tabSubagents')
      : kind === 'mcp'
        ? t('starred.tabMCP')
        : kind === 'hook'
          ? t('starred.tabHooks')
          : t('starred.tabSkills')

  const resultLabel = itemsLoading
    ? t('common.loading')
    : kind === 'subagent'
      ? t('starred.showingNSubagents', { count: visibleItems.length })
      : kind === 'mcp'
        ? t('starred.showingNMCP', { count: visibleItems.length })
        : kind === 'hook'
          ? t('starred.showingNHooks', { count: visibleItems.length })
          : t('common.showingNSkills', { count: visibleItems.length })

  const searchPlaceholder = kind === 'subagent'
    ? (currentRepo ? t('starred.searchCurrentRepoSubagents') : t('starred.searchAllReposSubagents'))
    : kind === 'mcp'
      ? (currentRepo ? t('starred.searchCurrentRepoMCP') : t('starred.searchAllReposMCP'))
      : kind === 'hook'
        ? (currentRepo ? t('starred.searchCurrentRepoHooks') : t('starred.searchAllReposHooks'))
        : (currentRepo ? t('starred.searchCurrentRepo') : t('starred.searchAllRepos'))

  const importButtonLabel = kind === 'subagent'
    ? t('starred.importToMySubagents')
    : kind === 'mcp'
      ? t('starred.importToMyMCP')
      : kind === 'hook'
        ? t('starred.importToMyHooks')
        : t('starred.importToMySkills')

  const addRepoDialogTitle = !isBuiltin
    ? t('starred.addRepoTitleCustom', { group: kindLabel })
    : kind === 'subagent'
      ? t('starred.addRepoTitleSubagent')
      : kind === 'mcp'
        ? t('starred.addRepoTitleMCP')
        : kind === 'hook'
          ? t('starred.addRepoTitleHook')
          : t('starred.addRepoTitleSkill')

  const addRepoDialogHint = !isBuiltin
    ? t('starred.addHintCustom')
    : kind === 'subagent'
      ? t('starred.addHintSubagent')
      : kind === 'mcp'
        ? t('starred.addHintMCP')
        : kind === 'hook'
          ? t('starred.addHintHook')
          : t('starred.addHint')

  return (
    <div className="flex flex-col h-full">
      {/* Toolbar */}
      <div className="flex items-center gap-3 px-6 py-4 flex-wrap" style={{ borderBottom: '1px solid var(--border-base)' }}>
        {currentRepo ? (
          <div className="flex items-center gap-2 flex-wrap">
            <GlassButton
              size="md"
              icon={<ChevronLeft />}
              iconPosition="start"
              onClick={() => {
                navigate(buildStarredRepoPath(kind))
                setSelectMode(false)
                setSelectedKeys(new Set())
                setNoteRepoURL(null)
              }}
            >
              {currentRepo.split('/').slice(-2).join('/')}
            </GlassButton>
            <span
              className="text-[11px] px-2 py-0.5 rounded-full"
              style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)', border: '1px solid var(--border-base)' }}
            >
              {kindLabel}
            </span>
            {currentRepoObj?.subGroup && (
              <span
                className="text-[11px] px-2 py-0.5 rounded-full"
                style={{ background: 'var(--bg-elevated)', color: 'var(--text-secondary)', border: '1px solid var(--border-base)' }}
              >
                {currentRepoObj.subGroup}
              </span>
            )}
            {currentRepoObj && (
              <GlassButton
                size="sm"
                material="clear"
                icon={<FileText />}
                iconPosition="start"
                className={currentRepoObj.note?.trim() ? 'text-[var(--accent-primary)]' : 'text-[var(--text-muted)]'}
                onClick={() => setNoteRepoURL(prev => prev === currentRepoObj.url ? null : currentRepoObj.url)}
              >
                {t('starred.noteBtn')}
              </GlassButton>
            )}
          </div>
        ) : (
          <div className="flex items-center gap-2.5 flex-wrap min-w-0">
            <h2 className="text-sm font-medium flex items-center gap-2 shrink-0" style={{ color: 'var(--text-primary)' }}>
              <Star size={14} /> {t('starred.title')}
            </h2>
            <div className="flex items-center gap-1.5 overflow-x-auto max-w-full">
              <GlassTabs
                aria-label={t('starred.panelTabs')}
                size="md"
                value={kind}
                onValueChange={value => handleKindChange(value as StarRepoKind)}
                highlightClassName="bg-[var(--bg-elevated)]"
                options={groupTabOptions}
              />
              <GlassButton
                size="sm"
                material="clear"
                className="w-8 !px-0 shrink-0 text-[var(--text-muted)]"
                aria-label={t('starred.newGroup')}
                title={t('starred.newGroup')}
                icon={<Plus />}
                onClick={() => {
                  setGroupNameInput('')
                  setGroupError('')
                  setShowCreateGroup(true)
                }}
              />
              {currentGroup && !currentGroup.builtin && (
                <GlassMenu>
                  <GlassMenuTrigger
                    asChild
                    aria-label={t('starred.manageGroup')}
                    title={t('starred.manageGroup')}
                  >
                    <GlassButton
                      size="sm"
                      material="clear"
                      className="w-8 !px-0 shrink-0 text-[var(--text-muted)]"
                      icon={<MoreHorizontal />}
                    />
                  </GlassMenuTrigger>
                  <GlassMenuContent side="bottom" align="start" className="min-w-36 z-50">
                    <GlassMenuItem
                      onSelect={() => {
                        setRenameGroupInput(currentGroup.name || '')
                        setGroupError('')
                        setShowRenameGroup(true)
                      }}
                    >
                      <Pencil size={13} /> {t('starred.renameGroup')}
                    </GlassMenuItem>
                    <GlassMenuItem
                      onSelect={() => setShowDeleteGroup(true)}
                      className="text-[var(--color-error)]"
                    >
                      <Trash2 size={13} /> {t('starred.deleteGroup')}
                    </GlassMenuItem>
                  </GlassMenuContent>
                </GlassMenu>
              )}
            </div>
          </div>
        )}

        {itemGridVisible ? (
          <SkillListControls
            search={search}
            onSearchChange={setSearch}
            sortOrder={sortOrder}
            onSortOrderChange={setSortOrder}
            placeholder={searchPlaceholder}
            resultLabel={resultLabel}
            searchClassName="max-w-[420px]"
          />
        ) : (
          <div className="flex-1 flex items-center gap-2 min-w-[180px] max-w-[360px]">
            <GlassInput
              size="sm"
              value={repoSearch}
              onValueChange={setRepoSearch}
              placeholder={t('starred.searchRepos')}
              aria-label={t('starred.searchRepos')}
              clearLabel={t('common.clear')}
              start={<Search size={13} />}
              className="w-full"
            />
          </div>
        )}

        {selectMode ? (
          <div className="flex flex-wrap items-center gap-2">
            <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={() => toggleSelectAll(visibleItems)}>
              {selectedKeys.size === visibleItems.length ? t('common.deselectAll') : t('common.selectAll')}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              icon={<Download />}
              iconPosition="start"
              onClick={() => {
                setImportOverwrite(false)
                setShowImportDialog(true)
              }}
              disabled={selectedKeys.size === 0}
            >
              {importButtonLabel} {selectedKeys.size > 0 ? `(${selectedKeys.size})` : ''}
            </GlassButton>
            <GlassButton size="md" onClick={() => { setSelectMode(false); setSelectedKeys(new Set()) }}>
              {t('common.cancel')}
            </GlassButton>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2 ml-auto">
            {!currentRepo && isBuiltin && (
              <GlassTabs
                aria-label={t('starred.viewMode')}
                size="md"
                value={view}
                onValueChange={value => setView(value as 'folder' | 'flat')}
                highlightClassName="bg-[var(--bg-elevated)]"
                options={[
                  { value: 'folder', label: t('starred.folder'), icon: <Folder /> },
                  { value: 'flat', label: t('starred.flat'), icon: <LayoutGrid /> },
                ]}
              />
            )}
            {itemGridVisible && !itemsLoading && visibleItems.length > 0 && (
              <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={() => setSelectMode(true)}>
                {t('starred.batchImport')}
              </GlassButton>
            )}
            {isBuiltin && (
              <GlassButton
                size="md"
                icon={<RefreshCw className={syncing ? 'animate-spin' : ''} />}
                iconPosition="start"
                onClick={handleUpdateAll}
                disabled={syncing || repos.length === 0}
              >
                {t('starred.updateAll')}
              </GlassButton>
            )}
            {!currentRepo && (
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                icon={<Plus />}
                iconPosition="start"
                onClick={openAddDialog}
              >
                {t('starred.addRepo')}
              </GlassButton>
            )}
          </div>
        )}
      </div>

      {/* Main Split Content */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {!currentRepo && (
          <StarRepoSubGroupPanel
            groupID={kind}
            subGroups={currentSubGroups}
            counts={subGroupCounts}
            selected={selectedSubGroup}
            draggingRepoURL={draggingRepoURL}
            onSelect={setSelectedSubGroup}
            onDropRepo={(repoURL, targetSubGroup) => {
              setDraggingRepoURL(null)
              void handleMoveSubGroup(repoURL, targetSubGroup)
            }}
            onRefresh={async () => {
              await Promise.all([loadGroups(), loadRepos(kind)])
            }}
          />
        )}

        <div className="flex-1 overflow-y-auto p-6 min-w-0">
          {!currentRepo && (!isBuiltin || view === 'folder') ? (
            <RepoGrid
              kind={kind}
              isBuiltin={isBuiltin}
              groupLabel={kindLabel}
              repos={visibleRepos}
              totalReposInGroup={repos.length}
              subGroups={currentSubGroups}
              selectedSubGroup={selectedSubGroup}
              loading={reposLoading || (isBuiltin && allItemsLoading)}
              repoItemCounts={repoItemCounts}
              updatingRepoURLs={updatingRepoURLs}
              activeNoteRepoURL={noteRepoURL}
              onEnter={repo => {
                if (isBuiltin) {
                  navigate(buildStarredRepoPath(kind, repo.url))
                } else {
                  setNoteRepoURL(repo.url)
                }
              }}
              onOpenNote={repo => setNoteRepoURL(prev => prev === repo.url ? null : repo.url)}
              onMoveSubGroup={(url, targetSubGroup) => { void handleMoveSubGroup(url, targetSubGroup) }}
              onDragStartRepo={url => setDraggingRepoURL(url)}
              onDragEndRepo={() => setDraggingRepoURL(null)}
              onUpdate={handleUpdateOne}
              onRemove={handleRemove}
            />
          ) : kind === 'skill' ? (
            <SkillGrid
              skills={visibleItems}
              loading={itemsLoading}
              selectMode={selectMode}
              selectedPaths={selectedKeys}
              onToggle={toggleSelectKey}
              showRepo
            />
          ) : kind === 'subagent' ? (
            <SubagentCandidateGrid
              items={visibleItems as StarSubagentItem[]}
              loading={itemsLoading}
              selectMode={selectMode}
              selectedKeys={selectedKeys}
              onToggle={toggleSelectKey}
              onOpenDetail={item => { void openSubagentDetail(item) }}
              showRepo={!currentRepo}
            />
          ) : kind === 'hook' ? (
            <HookCandidateGrid
              items={visibleItems as StarHookEntry[]}
              loading={itemsLoading}
              selectMode={selectMode}
              selectedKeys={selectedKeys}
              onToggle={toggleSelectKey}
              onOpenDetail={item => {
                setDetailHookOverwrite(false)
                setDetailHook(item)
              }}
              showRepo={!currentRepo}
            />
          ) : (
            <MCPCandidateGrid
              items={visibleItems as StarMCPItem[]}
              loading={itemsLoading}
              selectMode={selectMode}
              selectedKeys={selectedKeys}
              onToggle={toggleSelectKey}
              onOpenDetail={item => setDetailMCP(item)}
              showRepo={!currentRepo}
            />
          )}
        </div>

        <StarRepoNoteDrawer
          repo={activeNoteRepo}
          subGroups={currentSubGroups}
          onClose={() => setNoteRepoURL(null)}
          onUpdated={async () => {
            await loadRepos(kind)
          }}
        />
      </div>

      {/* Create custom group dialog */}
      <GlassDialog
        open={showCreateGroup}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowCreateGroup(false)
          setGroupError('')
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Bookmark style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.newGroupTitle')}</GlassDialogTitle>
          <GlassInput
            size="md"
            value={groupNameInput}
            onValueChange={setGroupNameInput}
            onKeyDown={e => {
              if (e.key === 'Enter' && !groupSaving && groupNameInput.trim()) {
                e.preventDefault()
                void handleCreateGroup()
              }
            }}
            placeholder={t('starred.newGroupPlaceholder')}
            aria-label={t('starred.newGroupTitle')}
            clearLabel={t('common.clear')}
            className="w-full"
          />
          {groupError && (
            <div
              className="flex items-start gap-2 rounded-xl px-3 py-2 text-sm"
              style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}
            >
              <AlertCircle size={15} className="mt-0.5 shrink-0" />
              <span>{groupError}</span>
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setShowCreateGroup(false); setGroupError('') }}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleCreateGroup()} disabled={groupSaving || !groupNameInput.trim()}>
              {t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Rename custom group dialog */}
      <GlassDialog
        open={showRenameGroup}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowRenameGroup(false)
          setGroupError('')
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Pencil style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.renameGroupTitle')}</GlassDialogTitle>
          <GlassInput
            size="md"
            value={renameGroupInput}
            onValueChange={setRenameGroupInput}
            onKeyDown={e => {
              if (e.key === 'Enter' && !groupSaving && renameGroupInput.trim()) {
                e.preventDefault()
                void handleRenameGroup()
              }
            }}
            placeholder={t('starred.newGroupPlaceholder')}
            aria-label={t('starred.renameGroupTitle')}
            clearLabel={t('common.clear')}
            className="w-full"
          />
          {groupError && (
            <div
              className="flex items-start gap-2 rounded-xl px-3 py-2 text-sm"
              style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}
            >
              <AlertCircle size={15} className="mt-0.5 shrink-0" />
              <span>{groupError}</span>
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setShowRenameGroup(false); setGroupError('') }}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleRenameGroup()} disabled={groupSaving || !renameGroupInput.trim()}>
              {t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete custom group dialog */}
      <GlassDialog open={showDeleteGroup} onOpenChange={next => { if (!next && !deletingGroup) setShowDeleteGroup(false) }}>
        <GlassDialogContent className="w-[min(440px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertCircle style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.deleteGroupTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {repos.length > 0
              ? t('starred.deleteGroupWithReposDesc', { name: kindLabel, count: repos.length })
              : t('starred.deleteGroupDesc', { name: kindLabel })}
          </GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose disabled={deletingGroup}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" disabled={deletingGroup} onClick={() => { void handleDeleteGroup() }}>
              {t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Add repo dialog */}
      <GlassDialog
        open={showAdd}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowAdd(false)
          setAddError('')
        }}
      >
        <GlassDialogContent className="w-[min(500px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Star style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{addRepoDialogTitle}</GlassDialogTitle>
          <div className="space-y-3">
            <GlassInput
              size="md"
              value={addUrl}
              onValueChange={value => setAddUrl(value)}
              onKeyDown={e => {
                if (e.key === 'Enter' && !adding && addUrl.trim()) {
                  e.preventDefault()
                  void handleAddRepo()
                }
              }}
              placeholder={t('starred.urlPlaceholder')}
              aria-label={addRepoDialogTitle}
              clearLabel={t('common.clear')}
              className="w-full"
            />
            {currentSubGroups.length > 0 && (
              <div className="space-y-1">
                <label className="text-xs opacity-70">{t('starred.subGroupLabel')}</label>
                <GlassSelect
                  label={<span className="sr-only">{t('starred.subGroupLabel')}</span>}
                  className="w-full"
                  value={addSubGroup || uncategorizedSelectValue}
                  onValueChange={value => setAddSubGroup(!value || value === uncategorizedSelectValue ? '' : value)}
                  options={[
                    { value: uncategorizedSelectValue, label: t('starred.subGroupUncategorized') },
                    ...currentSubGroups.map(sub => ({ value: sub, label: sub })),
                  ]}
                />
              </div>
            )}
            <div className="space-y-1">
              <label className="text-xs opacity-70">{t('starred.noteLabel')}</label>
              <textarea
                rows={4}
                value={addNote}
                onChange={e => setAddNote(e.target.value)}
                placeholder={t('starred.notePlaceholder')}
                className="input-base w-full rounded-xl px-3 py-2 text-xs font-mono resize-y"
              />
            </div>
          </div>
          <p className="text-xs opacity-60">{addRepoDialogHint}</p>
          {addError && (
            <div
              className="flex items-start gap-2 rounded-xl px-3 py-2 text-sm"
              style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}
            >
              <AlertCircle size={15} className="mt-0.5 shrink-0" />
              <span>{addError}</span>
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setShowAdd(false); setAddError('') }}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleAddRepo()} disabled={adding || !addUrl.trim()}>
              {adding ? (isBuiltin ? t('starred.cloning') : t('common.saving')) : t('starred.addBtn')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Import dialog (library-only, never pushes directly to agents) */}
      <GlassDialog
        open={showImportDialog}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowImportDialog(false)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Download style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>
            {kind === 'subagent'
              ? t('starred.importSubagentTitle')
              : kind === 'mcp'
                ? t('starred.importMCPTitle')
                : kind === 'hook'
                  ? t('starred.importHookTitle')
                  : t('starred.selectCategory')}
          </GlassDialogTitle>
          {kind === 'skill' && (
            <GlassSelect
              label={<span className="sr-only">{t('starred.selectCategory')}</span>}
              className="w-full"
              value={importSkillCategory || null}
              onValueChange={value => setImportSkillCategory(value ?? '')}
              options={skillCategories.map(c => ({ value: c, label: c }))}
            />
          )}
          {kind === 'subagent' && (
            <>
              <GlassDialogDescription>{t('starred.importSubagentDesc')}</GlassDialogDescription>
              <GlassSelect
                label={<span className="sr-only">{t('starred.selectCategory')}</span>}
                className="w-full"
                value={importSubagentCategory}
                onValueChange={value => setImportSubagentCategory(value ?? keepRepoCategoryValue)}
                options={[
                  { value: keepRepoCategoryValue, label: t('starred.keepRepoCategory') },
                  ...subagentCategories.map(c => ({ value: c, label: c })),
                ]}
              />
              <Checkbox
                size="sm"
                label={t('starred.overwriteExistingSubagent')}
                checked={importOverwrite}
                onChange={setImportOverwrite}
              />
            </>
          )}
          {kind === 'mcp' && (
            <>
              <GlassDialogDescription>{t('starred.importMCPDesc')}</GlassDialogDescription>
              {selectedMCPSecretCount > 0 && (
                <div
                  className="rounded-xl px-3 py-2 text-xs"
                  style={{ background: 'rgba(245,158,11,0.1)', border: '1px solid rgba(245,158,11,0.28)', color: 'var(--color-warning)' }}
                >
                  {t('starred.mcpSecretHint', { count: selectedMCPSecretCount })}
                </div>
              )}
              <Checkbox
                size="sm"
                label={t('starred.overwriteExistingMCP')}
                checked={importOverwrite}
                onChange={setImportOverwrite}
              />
            </>
          )}
          {kind === 'hook' && (
            <>
              <GlassDialogDescription>{t('starred.importHookDesc')}</GlassDialogDescription>
              <Checkbox
                size="sm"
                label={t('starred.overwriteExistingHook')}
                checked={importOverwrite}
                onChange={setImportOverwrite}
              />
            </>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setShowImportDialog(false)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleBatchImport()} disabled={importing}>
              {importing ? t('starred.importing') : t('starred.importN', { count: selectedKeys.size })}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Subagent detail preview dialog */}
      <GlassDialog open={detailSubagent !== null} onOpenChange={next => { if (!next) setDetailSubagent(null) }}>
        <GlassDialogContent className="w-[min(560px,calc(100%-2rem))]">
          {detailSubagent && (
            <>
              <GlassDialogTitle>
                {detailSubagent.emoji ? `${detailSubagent.emoji} ` : ''}{detailSubagent.displayName || detailSubagent.name}
              </GlassDialogTitle>
              <GlassDialogDescription>
                {detailSubagent.name} · {detailSubagent.category} · {detailSubagent.repoName}
              </GlassDialogDescription>
              {detailSubagent.description && (
                <p className="text-xs opacity-80">{detailSubagent.description}</p>
              )}
              {detailSubagent.vibe && (
                <p className="text-xs italic opacity-60">{detailSubagent.vibe}</p>
              )}
              <div
                className="min-h-0 rounded-xl px-3 py-2 max-h-80 overflow-y-auto"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                {detailSubagentLoading
                  ? <p className="text-xs opacity-60">{t('common.loading')}</p>
                  : <pre className="text-[11px] whitespace-pre-wrap break-all" style={{ color: 'var(--text-secondary)' }}>{detailSubagentContent}</pre>}
              </div>
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDetailSubagent(null)}>{t('common.close')}</GlassDialogClose>
                <GlassDialogClose
                  variant="solid"
                  disabled={singleImporting}
                  onClick={() => void handleSingleImportSubagent(detailSubagent)}
                >
                  {singleImporting ? t('starred.importing') : t('starred.importThisToMySubagents')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* MCP detail preview dialog */}
      <GlassDialog open={detailMCP !== null} onOpenChange={next => { if (!next) setDetailMCP(null) }}>
        <GlassDialogContent className="w-[min(540px,calc(100%-2rem))]">
          {detailMCP && (
            <>
              <GlassDialogTitle className="flex items-center gap-2">
                <span>{detailMCP.name}</span>
                <span
                  className="text-[11px] uppercase px-1.5 py-0.5 rounded font-mono"
                  style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}
                >
                  {detailMCP.transport}
                </span>
              </GlassDialogTitle>
              <GlassDialogDescription>
                {detailMCP.repoName} · {t('starred.mcpSourceFile')}: {detailMCP.subPath}
              </GlassDialogDescription>
              {detailMCP.description && (
                <p className="text-xs opacity-80">{detailMCP.description}</p>
              )}
              <div
                className="flex flex-col gap-2 rounded-xl p-3 text-xs"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                {detailMCP.transport === 'stdio' ? (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('starred.mcpCommand')}</p>
                    <code className="font-mono text-[11px] break-all" style={{ color: 'var(--text-primary)' }}>
                      {[detailMCP.command, ...(detailMCP.args ?? [])].filter(Boolean).join(' ')}
                    </code>
                  </div>
                ) : (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('starred.mcpURL')}</p>
                    <code className="font-mono text-[11px] break-all" style={{ color: 'var(--text-primary)' }}>
                      {detailMCP.url}
                    </code>
                  </div>
                )}

                {((detailMCP.env && Object.keys(detailMCP.env).length > 0) || (detailMCP.secretEnvKeys && detailMCP.secretEnvKeys.length > 0)) && (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('starred.mcpEnvVars')}</p>
                    <div className="flex flex-wrap gap-1.5">
                      {Object.entries(detailMCP.env ?? {}).map(([k, v]) => (
                        <span key={k} className="font-mono text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
                          {k}={v}
                        </span>
                      ))}
                      {(detailMCP.secretEnvKeys ?? []).map(k => (
                        <span key={k} className="inline-flex items-center gap-1 font-mono text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'rgba(245,158,11,0.12)', color: 'var(--color-warning)' }}>
                          <Lock size={10} /> {k} ({t('starred.mcpSecretBadge')})
                        </span>
                      ))}
                    </div>
                  </div>
                )}

                {((detailMCP.headers && Object.keys(detailMCP.headers).length > 0) || (detailMCP.secretHeaderKeys && detailMCP.secretHeaderKeys.length > 0)) && (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('starred.mcpHeaders')}</p>
                    <div className="flex flex-wrap gap-1.5">
                      {Object.entries(detailMCP.headers ?? {}).map(([k, v]) => (
                        <span key={k} className="font-mono text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
                          {k}: {v}
                        </span>
                      ))}
                      {(detailMCP.secretHeaderKeys ?? []).map(k => (
                        <span key={k} className="inline-flex items-center gap-1 font-mono text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'rgba(245,158,11,0.12)', color: 'var(--color-warning)' }}>
                          <Lock size={10} /> {k} ({t('starred.mcpSecretBadge')})
                        </span>
                      ))}
                    </div>
                  </div>
                )}
              </div>
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDetailMCP(null)}>{t('common.close')}</GlassDialogClose>
                <GlassDialogClose
                  variant="solid"
                  disabled={singleImporting}
                  onClick={() => void handleSingleImportMCP(detailMCP)}
                >
                  {singleImporting ? t('starred.importing') : t('starred.importThisToMyMCP')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Hook detail preview dialog */}
      <GlassDialog open={detailHook !== null} onOpenChange={next => { if (!next) setDetailHook(null) }}>
        <GlassDialogContent className="w-[min(540px,calc(100%-2rem))]">
          {detailHook && (
            <>
              <GlassDialogTitle className="flex items-center gap-2 flex-wrap">
                <span>{detailHook.name}</span>
                <span
                  className="text-[11px] px-1.5 py-0.5 rounded font-mono"
                  style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}
                >
                  {detailHook.event}
                </span>
                <span
                  className="text-[11px] px-1.5 py-0.5 rounded font-mono"
                  style={{ background: 'var(--bg-elevated)', color: 'var(--text-secondary)' }}
                >
                  {detailHook.handlerType}
                </span>
              </GlassDialogTitle>
              <GlassDialogDescription>
                {detailHook.repoName} · {t('starred.hookSourceFile')}: {detailHook.subPath}
              </GlassDialogDescription>
              {detailHook.description && (
                <p className="text-xs opacity-80">{detailHook.description}</p>
              )}
              <div
                className="flex flex-col gap-2 rounded-xl p-3 text-xs"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                {detailHook.command && (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('hooks.fieldCommand')}</p>
                    <code className="font-mono text-[11px] break-all" style={{ color: 'var(--text-primary)' }}>
                      {detailHook.command}
                    </code>
                  </div>
                )}
                {detailHook.url && (
                  <div>
                    <p className="text-[11px] mb-1 opacity-60">{t('hooks.fieldWebhookUrl')}</p>
                    <code className="font-mono text-[11px] break-all" style={{ color: 'var(--text-primary)' }}>
                      {detailHook.url}
                    </code>
                  </div>
                )}
                {detailHook.scriptCount > 0 && (
                  <p className="text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                    {t('starred.hookScriptsCount', { count: detailHook.scriptCount })}
                  </p>
                )}
              </div>
              <Checkbox
                size="sm"
                label={t('starred.overwriteExistingHook')}
                checked={detailHookOverwrite}
                onChange={setDetailHookOverwrite}
              />
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDetailHook(null)}>{t('common.close')}</GlassDialogClose>
                <GlassDialogClose
                  variant="solid"
                  disabled={singleImporting}
                  onClick={() => void handleSingleImportHook(detailHook)}
                >
                  {singleImporting ? t('starred.importing') : t('starred.importThisToMyHooks')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* HTTP auth dialog */}
      <GlassDialog
        open={showHttpAuthDialog}
        onOpenChange={(next, details) => {
          if (next) return
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowHttpAuthDialog(false)
        }}
      >
        <GlassDialogContent className="w-[min(460px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Lock style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.authTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.authDesc')}</GlassDialogDescription>
          <div className="space-y-2">
            <GlassInput
              size="md"
              value={authUsername}
              onValueChange={value => setAuthUsername(value)}
              placeholder={t('starred.username')}
              aria-label={t('starred.username')}
              clearLabel={t('common.clear')}
              className="w-full"
            />
            <GlassInput
              size="md"
              type="password"
              value={authPassword}
              onValueChange={value => setAuthPassword(value)}
              onKeyDown={e => {
                if (e.key === 'Enter' && !authAdding) {
                  e.preventDefault()
                  void handleAuthRetry()
                }
              }}
              placeholder={t('starred.password')}
              aria-label={t('starred.password')}
              clearLabel={t('common.clear')}
              className="w-full"
            />
          </div>
          {authError && (
            <div
              className="flex items-start gap-2 rounded-xl px-3 py-2 text-sm"
              style={{ background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)', color: 'var(--color-error)' }}
            >
              <AlertCircle size={15} className="mt-0.5 shrink-0" />
              <span>{authError}</span>
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setShowHttpAuthDialog(false)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleAuthRetry()} disabled={authAdding}>
              {authAdding ? t('starred.connecting') : t('common.confirm')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* SSH auth error dialog */}
      <GlassDialog open={showSshErrorDialog} onOpenChange={next => { if (!next) setShowSshErrorDialog(false) }}>
        <GlassDialogContent className="w-[min(460px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <KeyRound style={{ color: 'var(--color-warning)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.sshTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.sshDesc')}</GlassDialogDescription>
          <ul className="text-sm space-y-1.5 list-disc list-inside opacity-80">
            <li>{t('starred.sshCheckKeygen')}（<code>ssh-keygen</code>）</li>
            <li>{t('starred.sshCheckPubkey')}</li>
            <li>{t('starred.sshCheckAgent')}（<code>ssh-add</code>）</li>
            <li>{t('starred.sshCheckHttps')}</li>
          </ul>
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.close')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

function RepoGrid({
  kind,
  isBuiltin,
  groupLabel,
  repos,
  totalReposInGroup,
  subGroups,
  selectedSubGroup,
  loading,
  repoItemCounts,
  updatingRepoURLs,
  activeNoteRepoURL,
  onEnter,
  onOpenNote,
  onMoveSubGroup,
  onDragStartRepo,
  onDragEndRepo,
  onUpdate,
  onRemove,
}: {
  kind: StarRepoKind
  isBuiltin: boolean
  groupLabel: string
  repos: StarRepoItem[]
  totalReposInGroup: number
  subGroups: string[]
  selectedSubGroup: string | null
  loading: boolean
  repoItemCounts: Map<string, number>
  updatingRepoURLs: Set<string>
  activeNoteRepoURL: string | null
  onEnter: (repo: StarRepoItem) => void
  onOpenNote: (repo: StarRepoItem) => void
  onMoveSubGroup: (url: string, targetSubGroup: string) => void
  onDragStartRepo: (url: string) => void
  onDragEndRepo: () => void
  onUpdate: (url: string) => void
  onRemove: (url: string) => void
}) {
  const { t } = useLanguage()

  const parseRepoMeta = (repo: StarRepoItem) => {
    const source = String(repo?.source ?? '')
    const host = source.includes('/') ? source.split('/')[0] : ''
    const sourceName = source.includes('/') ? source.split('/').slice(1).join('/') : source
    return {
      host,
      displayName: repo?.name || sourceName || repo?.url || '',
    }
  }

  const formatCount = (count: number) => {
    if (kind === 'subagent') return t('starred.subagentCount', { count })
    if (kind === 'mcp') return t('starred.mcpCount', { count })
    if (kind === 'hook') return t('starred.hookCount', { count })
    return t('starred.skillCount', { count })
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (repos.length === 0) {
    const isSubGroupEmpty = totalReposInGroup > 0 && selectedSubGroup !== null
    const emptyTitle = isSubGroupEmpty
      ? t('starred.emptySubGroupTitle')
      : !isBuiltin
        ? t('starred.emptyTitleCustom', { group: groupLabel })
        : kind === 'subagent'
          ? t('starred.emptyTitleSubagent')
          : kind === 'mcp'
            ? t('starred.emptyTitleMCP')
            : kind === 'hook'
              ? t('starred.emptyTitleHook')
              : t('starred.emptyTitle')
    const emptyHint = isSubGroupEmpty
      ? t('starred.emptySubGroupHint')
      : !isBuiltin
        ? t('starred.emptyHintCustom')
        : kind === 'subagent'
          ? t('starred.emptyHintSubagent')
          : kind === 'mcp'
            ? t('starred.emptyHintMCP')
            : kind === 'hook'
              ? t('starred.emptyHintHook')
              : t('starred.emptyHint')

    return (
      <div className="flex flex-col items-center justify-center h-48 text-center" style={{ color: 'var(--text-muted)' }}>
        <Star size={32} className="mb-2 opacity-30" />
        <p className="text-sm">{emptyTitle}</p>
        <p className="text-xs mt-1">{emptyHint}</p>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 xl:grid-cols-3 gap-4">
      {repos.map((r) => {
        const { host, displayName } = parseRepoMeta(r)
        const itemCount = repoItemCounts.get(r.url) ?? 0
        const isUpdating = updatingRepoURLs.has(r.url)
        const notePreview = stripMarkdownToPlainText(r.note ?? '')
        const hasNote = notePreview.length > 0
        const isNoteOpen = activeNoteRepoURL === r.url

        return (
          <div
            key={`${kind}:${r.url}`}
            draggable
            onDragStart={e => {
              e.dataTransfer.setData('application/x-skillflow-star-repo-url', r.url)
              e.dataTransfer.setData('text/plain', r.url)
              e.dataTransfer.effectAllowed = 'move'
              onDragStartRepo(r.url)
            }}
            onDragEnd={onDragEndRepo}
            onClick={() => onEnter(r)}
            className="card-base p-4 cursor-pointer flex flex-col"
            style={isNoteOpen ? {
              borderColor: 'var(--border-accent)',
              boxShadow: 'var(--glow-accent-sm)',
            } : undefined}
          >
            <div className="flex justify-between items-start mb-2">
              <div className="flex-1 min-w-0 mr-2">
                <span className="font-medium text-sm truncate block" style={{ color: 'var(--text-primary)' }} title={displayName}>{displayName}</span>
                <div className="flex items-center gap-1.5 flex-wrap mt-1">
                  {host && (
                    <span className="text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)' }}>
                      {host}
                    </span>
                  )}
                  {r.subGroup && (
                    <span className="text-[11px] px-1.5 py-0.5 rounded truncate max-w-[120px]" style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)' }} title={r.subGroup}>
                      {r.subGroup}
                    </span>
                  )}
                  {isBuiltin && (
                    <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                      {formatCount(itemCount)}
                    </span>
                  )}
                </div>
              </div>
              <div className="flex gap-1 shrink-0" onClick={e => e.stopPropagation()}>
                <button
                  type="button"
                  onClick={() => onOpenNote(r)}
                  className="p-1 rounded transition-colors cursor-pointer"
                  style={{ color: hasNote || isNoteOpen ? 'var(--accent-primary)' : 'var(--text-muted)' }}
                  onMouseEnter={e => { e.currentTarget.style.color = 'var(--accent-primary)' }}
                  onMouseLeave={e => { e.currentTarget.style.color = hasNote || isNoteOpen ? 'var(--accent-primary)' : 'var(--text-muted)' }}
                  title={t('starred.noteBtn')}
                >
                  <FileText size={12} />
                </button>
                {subGroups.length > 0 && (
                  <GlassMenu>
                    <GlassMenuTrigger asChild>
                      <button
                        type="button"
                        className="p-1 rounded transition-colors cursor-pointer"
                        style={{ color: 'var(--text-muted)' }}
                        onMouseEnter={e => { e.currentTarget.style.color = 'var(--text-primary)' }}
                        onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                        title={t('starred.moveToSubGroup')}
                      >
                        <FolderInput size={12} />
                      </button>
                    </GlassMenuTrigger>
                    <GlassMenuContent side="bottom" align="end" className="min-w-36 z-50">
                      <GlassMenuItem onSelect={() => onMoveSubGroup(r.url, '')}>
                        {t('starred.subGroupUncategorized')}
                      </GlassMenuItem>
                      {subGroups.map(sub => (
                        <GlassMenuItem key={sub} onSelect={() => onMoveSubGroup(r.url, sub)}>
                          {sub}
                        </GlassMenuItem>
                      ))}
                    </GlassMenuContent>
                  </GlassMenu>
                )}
                <button
                  type="button"
                  onClick={() => { void shell.OpenURL(r.source ? `https://${r.source}` : r.url) }}
                  className="p-1 rounded transition-colors cursor-pointer"
                  style={{ color: 'var(--text-muted)' }}
                  onMouseEnter={e => { e.currentTarget.style.color = 'var(--accent-primary)' }}
                  onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                  title={t('starred.openInBrowser')}
                >
                  <ExternalLink size={12} />
                </button>
                {isBuiltin && (
                  <button
                    type="button"
                    onClick={() => onUpdate(r.url)}
                    disabled={isUpdating}
                    className="p-1 rounded transition-colors cursor-pointer"
                    style={{ color: 'var(--text-muted)' }}
                    onMouseEnter={e => { e.currentTarget.style.color = 'var(--text-primary)' }}
                    onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                    title={t('starred.updateBtn')}
                  >
                    <RefreshCw size={12} className={isUpdating ? 'animate-spin' : ''} />
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => onRemove(r.url)}
                  className="p-1 rounded transition-colors cursor-pointer"
                  style={{ color: 'var(--text-muted)' }}
                  onMouseEnter={e => { e.currentTarget.style.color = 'var(--color-error)' }}
                  onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                  title={t('starred.removeStarred')}
                >
                  <Trash2 size={12} />
                </button>
              </div>
            </div>

            {hasNote && (
              <p
                className="text-xs line-clamp-2 mb-2 leading-relaxed"
                style={{ color: 'var(--text-secondary)' }}
                title={notePreview}
              >
                {notePreview}
              </p>
            )}

            <div className="mt-auto">
              {isBuiltin && r.syncError ? (
                <p className="text-xs truncate" style={{ color: 'var(--color-error)' }} title={r.syncError}>{r.syncError}</p>
              ) : (
                <>
                  <p className="text-xs truncate" style={{ color: 'var(--text-muted)' }} title={r.source || r.url}>{r.source || r.url}</p>
                  {isBuiltin && (
                    <p className="text-xs mt-1" style={{ color: 'var(--text-muted)' }}>
                      {r.lastSync && r.lastSync !== '0001-01-01T00:00:00Z'
                        ? `${t('starred.syncAt')} ${new Date(r.lastSync).toLocaleString()}`
                        : t('starred.notSynced')}
                    </p>
                  )}
                </>
              )}
            </div>
          </div>
        )
      })}
    </div>
  )
}

function SkillGrid({ skills, loading, selectMode, selectedPaths, onToggle, showRepo = false }: {
  skills: any[]
  loading: boolean
  selectMode: boolean
  selectedPaths: Set<string>
  onToggle: (path: string) => void
  showRepo?: boolean
}) {
  const { t } = useLanguage()
  const visibility = useSkillStatusVisibility('starredRepos')
  const listState = getStarredRepoListState({ isLoading: loading, skillCount: skills.length })

  if (listState === 'loading') {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (listState === 'empty') {
    return (
      <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
        <p className="text-sm">{t('starred.noSkills')}</p>
      </div>
    )
  }
  return (
    <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
      {skills.map((sk: any) => {
        const src = sk.source || sk.repoUrl || ''
        const sourceType = src.includes('github.com') ? 'github' : src ? 'git' : undefined
        return (
          <SyncSkillCard
            key={sk.path}
            name={sk.name}
            path={sk.path}
            source={sourceType}
            subtitle={showRepo ? sk.repoName : undefined}
            imported={sk.imported}
            installedAgents={sk.installedAgents ?? []}
            showImported={visibility.includes('imported')}
            showInstalledAgents={visibility.includes('installedAgents')}
            showSelection={selectMode}
            selected={selectedPaths.has(sk.path)}
            onToggle={() => selectMode && onToggle(sk.path)}
          />
        )
      })}
    </div>
  )
}

function SubagentCandidateGrid({ items, loading, selectMode, selectedKeys, onToggle, onOpenDetail, showRepo = false }: {
  items: StarSubagentItem[]
  loading: boolean
  selectMode: boolean
  selectedKeys: Set<string>
  onToggle: (key: string) => void
  onOpenDetail: (item: StarSubagentItem) => void
  showRepo?: boolean
}) {
  const { t } = useLanguage()
  const listState = getStarredRepoListState({ isLoading: loading, skillCount: items.length })

  if (listState === 'loading') {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (listState === 'empty') {
    return (
      <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
        <Bot size={32} className="mb-2 opacity-30" />
        <p className="text-sm">{t('starred.noSubagents')}</p>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
      {items.map((item) => {
        const selected = selectedKeys.has(item.path)
        const installedCount = item.installedAgents?.length ?? 0
        return (
          <div
            key={item.path}
            onClick={() => selectMode ? onToggle(item.path) : onOpenDetail(item)}
            className="card-base relative flex min-h-[126px] flex-col gap-1.5 p-3.5 cursor-pointer select-none"
            style={selected ? {
              background: 'var(--accent-glow)',
              borderColor: 'var(--border-accent)',
              boxShadow: 'var(--glow-accent-sm)',
            } : undefined}
          >
            <div className="flex items-center gap-1.5 flex-wrap">
              <span className="max-w-[110px] truncate rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)' }}>
                {item.category}
              </span>
              {item.imported && (
                <span className="rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(64,181,138,0.14)', color: 'var(--color-success)' }}>
                  {t('common.imported')}
                </span>
              )}
              {installedCount > 0 && (
                <span className="rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(64,181,138,0.14)', color: 'var(--color-success)' }}>
                  {t('starred.installedToNAgents', { count: installedCount })}
                </span>
              )}
            </div>

            <p className="truncate text-sm font-medium mt-0.5" style={{ color: 'var(--text-primary)' }} title={item.displayName || item.name}>
              {item.emoji ? `${item.emoji} ` : ''}{item.displayName || item.name}
            </p>
            {item.description ? (
              <p className="line-clamp-2 text-[11px]" style={{ color: 'var(--text-secondary)' }}>{item.description}</p>
            ) : (
              <div className="h-[16px]" />
            )}

            <div className="mt-auto flex items-center justify-between pt-2">
              <span className="text-[11px] truncate pr-6" style={{ color: 'var(--text-muted)' }}>
                {showRepo ? item.repoName : item.subPath}
              </span>
            </div>

            {selectMode && <SelectionBadge selected={selected} />}
          </div>
        )
      })}
    </div>
  )
}

function MCPCandidateGrid({ items, loading, selectMode, selectedKeys, onToggle, onOpenDetail, showRepo = false }: {
  items: StarMCPItem[]
  loading: boolean
  selectMode: boolean
  selectedKeys: Set<string>
  onToggle: (key: string) => void
  onOpenDetail: (item: StarMCPItem) => void
  showRepo?: boolean
}) {
  const { t } = useLanguage()
  const listState = getStarredRepoListState({ isLoading: loading, skillCount: items.length })

  if (listState === 'loading') {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (listState === 'empty') {
    return (
      <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
        <Plug size={32} className="mb-2 opacity-30" />
        <p className="text-sm">{t('starred.noMCPServers')}</p>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
      {items.map((item) => {
        const key = mcpCandidateSelectionKey(item)
        const selected = selectedKeys.has(key)
        const needsSecrets = (item.secretEnvKeys?.length ?? 0) + (item.secretHeaderKeys?.length ?? 0) > 0
        const pushedCount = item.pushedAgents?.length ?? 0
        const endpointPreview = item.transport === 'stdio'
          ? [item.command, ...(item.args ?? [])].filter(Boolean).join(' ')
          : (item.url ?? '')

        return (
          <div
            key={key}
            role="button"
            tabIndex={0}
            onClick={() => selectMode ? onToggle(key) : onOpenDetail(item)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                if (selectMode) onToggle(key)
                else onOpenDetail(item)
              }
            }}
            className="card-base relative flex min-h-[132px] flex-col gap-1.5 p-3.5 cursor-pointer select-none focus:outline-none focus:ring-2 focus:ring-[var(--accent-primary)]"
            style={selected ? {
              background: 'var(--accent-glow)',
              borderColor: 'var(--border-accent)',
              boxShadow: 'var(--glow-accent-sm)',
            } : undefined}
          >
            <div className="flex items-center gap-1.5 flex-wrap">
              <span
                className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] uppercase font-mono"
                style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}
              >
                {item.transport === 'stdio' ? <Terminal size={10} /> : <Globe size={10} />}
                {item.transport}
              </span>
              {item.imported && (
                <span className="rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(64,181,138,0.14)', color: 'var(--color-success)' }}>
                  {t('common.imported')}
                </span>
              )}
              {needsSecrets && (
                <span className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(245,158,11,0.14)', color: 'var(--color-warning)' }}>
                  <Lock size={9} /> {t('starred.mcpNeedSecret')}
                </span>
              )}
              {pushedCount > 0 && (
                <span className="rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(64,181,138,0.14)', color: 'var(--color-success)' }}>
                  {t('starred.pushedToNAgents', { count: pushedCount })}
                </span>
              )}
            </div>

            <p className="truncate text-sm font-medium mt-0.5" style={{ color: 'var(--text-primary)' }} title={item.name}>
              {item.name}
            </p>
            {item.description ? (
              <p className="line-clamp-2 text-[11px]" style={{ color: 'var(--text-secondary)' }}>{item.description}</p>
            ) : endpointPreview ? (
              <p className="line-clamp-2 font-mono text-[11px]" style={{ color: 'var(--text-secondary)' }} title={endpointPreview}>
                {endpointPreview}
              </p>
            ) : (
              <div className="h-[16px]" />
            )}

            <div className="mt-auto flex items-center justify-between pt-2">
              <span className="text-[11px] truncate pr-6" style={{ color: 'var(--text-muted)' }} title={showRepo ? `${item.repoName} · ${item.subPath}` : item.subPath}>
                {showRepo ? `${item.repoName} · ${item.subPath}` : item.subPath}
              </span>
            </div>

            {selectMode && <SelectionBadge selected={selected} />}
          </div>
        )
      })}
    </div>
  )
}

function HookCandidateGrid({
  items,
  loading,
  selectMode,
  selectedKeys,
  onToggle,
  onOpenDetail,
  showRepo,
}: {
  items: StarHookEntry[]
  loading: boolean
  selectMode: boolean
  selectedKeys: Set<string>
  onToggle: (key: string) => void
  onOpenDetail: (item: StarHookEntry) => void
  showRepo: boolean
}) {
  const { t } = useLanguage()
  const listState = getStarredRepoListState({ isLoading: loading, skillCount: items.length })

  if (listState === 'loading') {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (listState === 'empty') {
    return (
      <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
        <Webhook size={32} className="mb-2 opacity-30" />
        <p className="text-sm">{t('starred.noHooks')}</p>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-3 xl:grid-cols-4 gap-4">
      {items.map((item) => {
        const key = mcpCandidateSelectionKey(item)
        const selected = selectedKeys.has(key)
        return (
          <div
            key={key}
            role="button"
            tabIndex={0}
            onClick={() => selectMode ? onToggle(key) : onOpenDetail(item)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                if (selectMode) onToggle(key)
                else onOpenDetail(item)
              }
            }}
            className="card-base relative flex min-h-[132px] flex-col gap-1.5 p-3.5 cursor-pointer select-none focus:outline-none focus:ring-2 focus:ring-[var(--accent-primary)]"
            style={selected ? {
              background: 'var(--accent-glow)',
              borderColor: 'var(--border-accent)',
              boxShadow: 'var(--glow-accent-sm)',
            } : undefined}
          >
            <div className="flex items-center gap-1.5 flex-wrap">
              <span
                className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-mono"
                style={{ background: 'var(--bg-elevated)', color: 'var(--accent-primary)' }}
              >
                {item.event}
              </span>
              <span className="rounded px-1.5 py-0.5 text-[10px] font-mono" style={{ background: 'var(--bg-elevated)', color: 'var(--text-secondary)' }}>
                {item.handlerType}
              </span>
              {item.imported && (
                <span className="rounded px-1.5 py-0.5 text-[10px]" style={{ background: 'rgba(64,181,138,0.14)', color: 'var(--color-success)' }}>
                  {t('common.imported')}
                </span>
              )}
            </div>
            <p className="truncate text-sm font-medium mt-0.5" style={{ color: 'var(--text-primary)' }} title={item.name}>
              {item.name}
            </p>
            <p className="line-clamp-2 font-mono text-[11px]" style={{ color: 'var(--text-secondary)' }}>
              {item.description || item.command || item.url}
            </p>
            <div className="mt-auto flex items-center justify-between pt-2">
              <span className="text-[11px] truncate pr-6" style={{ color: 'var(--text-muted)' }}>
                {showRepo ? `${item.repoName} · ${item.subPath}` : item.subPath}
              </span>
            </div>
            {selectMode && <SelectionBadge selected={selected} />}
          </div>
        )
      })}
    </div>
  )
}

function SelectionBadge({ selected }: { selected: boolean }) {
  return (
    <div
      className="absolute bottom-2.5 right-2.5 w-4 h-4 rounded border-2 flex items-center justify-center transition-all duration-150"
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
  )
}

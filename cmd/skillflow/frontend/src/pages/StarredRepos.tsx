import { useEffect, useLayoutEffect, useMemo, useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { shell } from '../lib/shell'
import {
  ListStarredRepos, AddStarredRepo, AddStarredRepoWithCredentials, RemoveStarredRepo,
  UpdateStarredRepo, UpdateAllStarredRepos,
  ListAllStarSkills, ListRepoStarSkills,
  ImportStarSkills, ListCategories,
  GetEnabledAgents, PushStarSkillsToAgents, PushStarSkillsToAgentsForce, CheckMissingAgentPushDirs,
} from '../lib/backend'
import { register } from '../lib/shell'
import {
  Star, RefreshCw, Plus, Trash2, LayoutGrid, Folder,
  ChevronLeft, CheckSquare, Download, AlertCircle, ExternalLink, ArrowUpToLine, Lock, KeyRound, FolderPlus,
} from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
import { toast } from '@/components/liquid-glass/glass-toast'
import SyncSkillCard from '../components/SyncSkillCard'
import { ToolIcon } from '../config/toolIcons'
import SkillListControls from '../components/SkillListControls'
import { useLanguage } from '../contexts/LanguageContext'
import { useSkillStatusVisibility } from '../contexts/SkillStatusVisibilityContext'
import { SkillSortOrder, filterAndSortSkills } from '../lib/skillList'
import { getStarredRepoListState } from '../lib/starredRepoListState'

export default function StarredRepos() {
  const { t } = useLanguage()
  const { repoEncoded } = useParams()
  const navigate = useNavigate()
  const currentRepo = repoEncoded ? decodeURIComponent(repoEncoded) : null

  const [repos, setRepos] = useState<any[]>([])
  const [repoSkills, setRepoSkills] = useState<any[]>([])
  const [allSkills, setAllSkills] = useState<any[]>([])
  const [reposLoading, setReposLoading] = useState(true)
  const [allSkillsLoading, setAllSkillsLoading] = useState(true)
  const [repoSkillsLoading, setRepoSkillsLoading] = useState(() => !!currentRepo)
  const [view, setView] = useState<'folder' | 'flat'>('folder')
  const [syncing, setSyncing] = useState(false)
  const [updatingRepoURLs, setUpdatingRepoURLs] = useState<Set<string>>(new Set())
  const [addUrl, setAddUrl] = useState('')
  const [showAdd, setShowAdd] = useState(false)
  const [adding, setAdding] = useState(false)
  const [addError, setAddError] = useState('')
  const [selectMode, setSelectMode] = useState(false)
  const [selectedPaths, setSelectedPaths] = useState<Set<string>>(new Set())
  const [categories, setCategories] = useState<string[]>([])
  const [importCategory, setImportCategory] = useState('')
  const [showImportDialog, setShowImportDialog] = useState(false)
  const [importing, setImporting] = useState(false)
  const [agents, setAgents] = useState<any[]>([])
  const [showPushToolDialog, setShowPushToolDialog] = useState(false)
  const [selectedAgents, setSelectedAgents] = useState<Set<string>>(new Set())
  const [pushingToAgents, setPushingToAgents] = useState(false)
  const [pushConflicts, setPushConflicts] = useState<any[]>([])
  const [showPushConflictDialog, setShowPushConflictDialog] = useState(false)
  const [missingDirs, setMissingDirs] = useState<{name: string, dir: string}[]>([])
  const [showMkdirDialog, setShowMkdirDialog] = useState(false)
  // Auth dialogs
  const [showHttpAuthDialog, setShowHttpAuthDialog] = useState(false)
  const [showSshErrorDialog, setShowSshErrorDialog] = useState(false)
  const [authUrl, setAuthUrl] = useState('')
  const [authUsername, setAuthUsername] = useState('')
  const [authPassword, setAuthPassword] = useState('')
  const [authError, setAuthError] = useState('')
  const [authAdding, setAuthAdding] = useState(false)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')

  const loadRepos = async () => {
    const r = await ListStarredRepos()
    setRepos(r ?? [])
  }

  const loadAllSkills = async () => {
    const s = await ListAllStarSkills()
    setAllSkills(s ?? [])
  }

  const loadRepoSkills = async (url: string) => {
    const s = await ListRepoStarSkills(url)
    setRepoSkills(s ?? [])
  }

  useEffect(() => {
    void loadRepos().finally(() => setReposLoading(false))
    void loadAllSkills().finally(() => setAllSkillsLoading(false))
    ListCategories().then(c => {
      setCategories(c ?? [])
      if (c && c.length > 0) setImportCategory(c[0])
    })
    GetEnabledAgents().then(a => setAgents(a ?? []))
    const off1 = register('star.sync.progress', () => loadRepos())
    const off2 = register('star.sync.done', () => { loadRepos(); loadAllSkills(); setSyncing(false) })
    return () => { off1?.(); off2?.() }
  }, [])

  useLayoutEffect(() => {
    if (!currentRepo) {
      setRepoSkillsLoading(false)
      return
    }

    let active = true
    setRepoSkillsLoading(true)
    ListRepoStarSkills(currentRepo)
      .then(s => {
        if (active) setRepoSkills(s ?? [])
      })
      .finally(() => {
        if (active) setRepoSkillsLoading(false)
      })

    return () => {
      active = false
    }
  }, [currentRepo])

  const handleAddRepo = async () => {
    setAdding(true); setAddError('')
    try {
      await AddStarredRepo(addUrl)
      setShowAdd(false); setAddUrl('')
      await Promise.all([loadRepos(), loadAllSkills()])
    } catch (e: any) {
      const msg = String(e?.message ?? e ?? t('starred.addFailed'))
      if (msg.startsWith('AUTH_SSH:')) {
        setShowAdd(false)
        setShowSshErrorDialog(true)
      } else if (msg.startsWith('AUTH_HTTP:')) {
        setAuthUrl(addUrl)
        setAuthUsername(''); setAuthPassword(''); setAuthError('')
        setShowHttpAuthDialog(true)
      } else {
        setAddError(msg)
      }
    } finally { setAdding(false) }
  }

  const handleAuthRetry = async () => {
    setAuthAdding(true); setAuthError('')
    try {
      await AddStarredRepoWithCredentials(authUrl, authUsername, authPassword)
      setShowHttpAuthDialog(false)
      setShowAdd(false); setAddUrl('')
      await Promise.all([loadRepos(), loadAllSkills()])
    } catch (e: any) {
      setAuthError(String(e?.message ?? e ?? t('starred.authFailed')))
    } finally { setAuthAdding(false) }
  }

  const handleUpdateAll = async () => {
    setSyncing(true)
    try {
      await UpdateAllStarredRepos()
    } finally {
      setSyncing(false)
      await Promise.all([loadRepos(), loadAllSkills()])
    }
  }

  const handleUpdateOne = async (url: string) => {
    setUpdatingRepoURLs(prev => {
      const next = new Set(prev)
      next.add(url)
      return next
    })
    try {
      await UpdateStarredRepo(url)
      await Promise.all([loadRepos(), loadAllSkills()])
    } finally {
      setUpdatingRepoURLs(prev => {
        const next = new Set(prev)
        next.delete(url)
        return next
      })
    }
  }

  const handleRemove = async (url: string) => {
    await RemoveStarredRepo(url)
    await Promise.all([loadRepos(), loadAllSkills()])
  }

  const toggleSelectPath = (path: string) => {
    setSelectedPaths(prev => {
      const next = new Set(prev)
      next.has(path) ? next.delete(path) : next.add(path)
      return next
    })
  }

  const toggleSelectAll = (skills: any[]) => {
    if (selectedPaths.size === skills.length) setSelectedPaths(new Set())
    else setSelectedPaths(new Set(skills.map((s: any) => s.path)))
  }

  const handleBatchImport = async () => {
    setImporting(true)
    try {
      const byRepo = new Map<string, string[]>()
      for (const path of selectedPaths) {
        const sk = skills.find((s: any) => s.path === path)
        if (!sk) continue
        const arr = byRepo.get(sk.repoUrl) ?? []
        arr.push(path)
        byRepo.set(sk.repoUrl, arr)
      }
      for (const [rURL, paths] of byRepo) {
        await ImportStarSkills(paths, rURL, importCategory)
      }
      setShowImportDialog(false)
      setSelectMode(false)
      setSelectedPaths(new Set())
      if (currentRepo) loadRepoSkills(currentRepo); else loadAllSkills()
    } catch (e: any) {
      console.error('Import failed:', e)
    } finally { setImporting(false) }
  }

  const doPushToAgents = async () => {
    setPushingToAgents(true)
    try {
      const paths = [...selectedPaths]
      const agentNames = [...selectedAgents]
      const conflicts = await PushStarSkillsToAgents(paths, agentNames)
      setShowPushToolDialog(false)
      if (conflicts && conflicts.length > 0) {
        setPushConflicts(conflicts)
        setShowPushConflictDialog(true)
      } else {
        setSelectMode(false)
        setSelectedPaths(new Set())
        const count = paths.length
        const agentCount = agentNames.length
        toast.success(t('starred.successMsg', { count, toolCount: agentCount }))
      }
    } catch (e: any) {
      console.error('Push to agents failed:', e)
    } finally {
      setPushingToAgents(false)
    }
  }

  const handlePushToAgents = async () => {
    const agentNames = [...selectedAgents]
    const missing = await CheckMissingAgentPushDirs(agentNames)
    if (missing && missing.length > 0) {
      setMissingDirs(missing as {name: string, dir: string}[])
      setShowMkdirDialog(true)
    } else {
      await doPushToAgents()
    }
  }

  const confirmMkdirAndPush = async () => {
    setShowMkdirDialog(false)
    setMissingDirs([])
    await doPushToAgents()
  }

  const handlePushToAgentsForce = async () => {
    try {
      for (const conflict of pushConflicts) {
        await PushStarSkillsToAgentsForce([conflict.skillPath], [conflict.agentName])
      }
      setShowPushConflictDialog(false)
      setSelectMode(false)
      setSelectedPaths(new Set())
      setPushConflicts([])
      toast.success(t('starred.successMsg', { count: selectedPaths.size, toolCount: selectedAgents.size }))
    } catch (e: any) {
      console.error('Force push failed:', e)
    }
  }

  const toggleAgent = (name: string) => {
    setSelectedAgents(prev => {
      const next = new Set(prev)
      next.has(name) ? next.delete(name) : next.add(name)
      return next
    })
  }

  const filteredRepoSkills = useMemo(
    () => filterAndSortSkills(repoSkills, search, sortOrder, skill => skill.name ?? ''),
    [repoSkills, search, sortOrder],
  )

  const filteredAllSkills = useMemo(
    () => filterAndSortSkills(allSkills, search, sortOrder, skill => skill.name ?? ''),
    [allSkills, search, sortOrder],
  )

  const skillGridVisible = !!currentRepo || view === 'flat'
  const skills = currentRepo ? filteredRepoSkills : filteredAllSkills
  const skillsLoading = currentRepo ? repoSkillsLoading : view === 'flat' ? allSkillsLoading : false
  const skillResultLabel = skillsLoading
    ? t('common.loading')
    : t('common.showingNSkills', { count: skills.length })
  const repoSkillCounts = useMemo(() => {
    const counts = new Map<string, number>()
    for (const skill of allSkills) {
      const repoURL = String(skill?.repoUrl ?? '')
      if (!repoURL) continue
      counts.set(repoURL, (counts.get(repoURL) ?? 0) + 1)
    }
    return counts
  }, [allSkills])

  const toolBtnStyle = (active: boolean) => active ? {
    background: 'var(--accent-glow)',
    color: 'var(--accent-primary)',
    border: '1px solid var(--border-accent)',
    boxShadow: 'var(--glow-accent-sm)',
  } : {
    background: 'var(--bg-elevated)',
    color: 'var(--text-secondary)',
    border: '1px solid var(--border-base)',
  }

  useEffect(() => {
    if (!selectMode || !skillGridVisible) return
    const visiblePaths = new Set(skills.map((skill: any) => skill.path))
    setSelectedPaths(prev => {
      const next = new Set([...prev].filter(path => visiblePaths.has(path)))
      return next.size === prev.size ? prev : next
    })
  }, [selectMode, skillGridVisible, skills])

  useEffect(() => {
    if (!skillGridVisible && selectMode) {
      setSelectMode(false)
      setSelectedPaths(new Set())
    }
  }, [skillGridVisible, selectMode])

  return (
    <div className="flex flex-col h-full">
      {/* Toolbar */}
      <div className="flex items-center gap-3 px-6 py-4 flex-wrap" style={{ borderBottom: '1px solid var(--border-base)' }}>
        {currentRepo ? (
          <GlassButton
            size="md"
            icon={<ChevronLeft />}
            iconPosition="start"
            onClick={() => { navigate('/starred'); setSelectMode(false); setSelectedPaths(new Set()) }}
          >
            {currentRepo.split('/').slice(-2).join('/')}
          </GlassButton>
        ) : (
          <h2 className="text-sm font-medium flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
            <Star size={14} /> {t('starred.title')}
          </h2>
        )}
        {skillGridVisible ? (
          <SkillListControls
            search={search}
            onSearchChange={setSearch}
            sortOrder={sortOrder}
            onSortOrderChange={setSortOrder}
            placeholder={currentRepo ? t('starred.searchCurrentRepo') : t('starred.searchAllRepos')}
            resultLabel={skillResultLabel}
            searchClassName="max-w-[420px]"
          />
        ) : (
          <div className="flex-1" />
        )}
        {selectMode ? (
          <div className="flex flex-wrap items-center gap-2">
            <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={() => toggleSelectAll(skills)}>
              {selectedPaths.size === skills.length ? t('common.deselectAll') : t('common.selectAll')}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--color-success)] text-white"
              icon={<ArrowUpToLine />}
              iconPosition="start"
              onClick={() => { setSelectedAgents(new Set()); setShowPushToolDialog(true) }}
              disabled={selectedPaths.size === 0}
            >
              {t('starred.pushToToolsCount')} {selectedPaths.size > 0 ? `(${selectedPaths.size})` : ''}
            </GlassButton>
            <GlassButton
              size="md"
              material="tinted"
              className="bg-[var(--btn-primary-bg)] text-white"
              icon={<Download />}
              iconPosition="start"
              onClick={() => setShowImportDialog(true)}
              disabled={selectedPaths.size === 0}
            >
              {t('starred.importToMySkills')} {selectedPaths.size > 0 ? `(${selectedPaths.size})` : ''}
            </GlassButton>
            <GlassButton size="md" onClick={() => { setSelectMode(false); setSelectedPaths(new Set()) }}>
              {t('common.cancel')}
            </GlassButton>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            {!currentRepo && (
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
            {skillGridVisible && !skillsLoading && skills.length > 0 && (
              <GlassButton size="md" icon={<CheckSquare />} iconPosition="start" onClick={() => setSelectMode(true)}>
                {t('starred.batchImport')}
              </GlassButton>
            )}
            <GlassButton
              size="md"
              icon={<RefreshCw className={syncing ? 'animate-spin' : ''} />}
              iconPosition="start"
              onClick={handleUpdateAll}
              disabled={syncing}
            >
              {t('starred.updateAll')}
            </GlassButton>
            {!currentRepo && (
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                icon={<Plus />}
                iconPosition="start"
                onClick={() => setShowAdd(true)}
              >
                {t('starred.addRepo')}
              </GlassButton>
            )}
          </div>
        )}
      </div>

      {/* Content */}
      <div className="flex-1 overflow-y-auto p-6">
        {currentRepo ? (
          <SkillGrid
            skills={filteredRepoSkills}
            loading={repoSkillsLoading}
            selectMode={selectMode}
            selectedPaths={selectedPaths}
            onToggle={toggleSelectPath}
            showRepo
          />
        ) : view === 'folder' ? (
          <RepoGrid
            repos={repos}
            loading={reposLoading || allSkillsLoading}
            repoSkillCounts={repoSkillCounts}
            updatingRepoURLs={updatingRepoURLs}
            onEnter={url => navigate(`/starred/${encodeURIComponent(url)}`)}
            onUpdate={handleUpdateOne}
            onRemove={handleRemove}
          />
        ) : (
          <SkillGrid
            skills={filteredAllSkills}
            loading={allSkillsLoading}
            selectMode={selectMode}
            selectedPaths={selectedPaths}
            onToggle={toggleSelectPath}
            showRepo
          />
        )}
      </div>

      {/* Add repo dialog */}
      <GlassDialog
        open={showAdd}
        onOpenChange={(next, details) => {
          if (next) return
          // Add keeps the pane open until handleAddRepo finishes: success closes
          // it, failure shows the error below (or opens the auth dialogs).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowAdd(false)
          setAddError('')
        }}
      >
        <GlassDialogContent className="w-[min(460px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Star style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.addRepoTitle')}</GlassDialogTitle>
          <GlassInput
            size="md"
            value={addUrl}
            onValueChange={value => setAddUrl(value)}
            onKeyDown={e => {
              if (e.key === 'Enter' && !adding && addUrl) {
                e.preventDefault()
                void handleAddRepo()
              }
            }}
            placeholder={t('starred.urlPlaceholder')}
            aria-label={t('starred.addRepoTitle')}
            clearLabel={t('common.clear')}
            className="w-full"
          />
          <p className="text-xs opacity-60">{t('starred.addHint')}</p>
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
            <GlassDialogClose variant="solid" onClick={() => void handleAddRepo()} disabled={adding || !addUrl}>
              {adding ? t('starred.cloning') : t('starred.addBtn')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Import to My Skills dialog */}
      <GlassDialog
        open={showImportDialog}
        onOpenChange={(next, details) => {
          if (next) return
          // Import keeps the pane open until handleBatchImport finishes.
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowImportDialog(false)
        }}
      >
        <GlassDialogContent className="w-[min(380px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Download style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.selectCategory')}</GlassDialogTitle>
          <GlassSelect
            label={<span className="sr-only">{t('starred.selectCategory')}</span>}
            className="w-full"
            value={importCategory || null}
            onValueChange={value => setImportCategory(value ?? '')}
            options={categories.map(c => ({ value: c, label: c }))}
          />
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setShowImportDialog(false)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleBatchImport()} disabled={importing}>
              {importing ? t('starred.importing') : t('starred.importN', { count: selectedPaths.size })}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Mkdir confirmation dialog */}
      <GlassDialog open={showMkdirDialog} onOpenChange={open => { if (!open) { setShowMkdirDialog(false); setMissingDirs([]) } }}>
        <GlassDialogContent className="w-[min(460px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <FolderPlus style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.mkdirTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.mkdirDesc')}</GlassDialogDescription>
          <ul className="min-h-0 space-y-1.5 max-h-40 overflow-y-auto">
            {missingDirs.map(d => (
              <li key={d.name} className="text-sm rounded-lg px-3 py-2" style={{ background: 'var(--bg-surface)' }}>
                <span className="font-medium">{d.name}</span>
                <span className="text-xs block truncate opacity-60" title={d.dir}>{d.dir}</span>
              </li>
            ))}
          </ul>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setShowMkdirDialog(false); setMissingDirs([]) }}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" action={() => confirmMkdirAndPush()}>{t('starred.createAndPush')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Push to agent dialog */}
      <GlassDialog
        open={showPushToolDialog}
        onOpenChange={(next, details) => {
          if (next) return
          // Push keeps the pane open until doPushToAgents finishes (it may also
          // open the mkdir dialog on top while this one stays up).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowPushToolDialog(false)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <ArrowUpToLine style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.pushToTools')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.pushDialogDesc')}</GlassDialogDescription>
          {agents.length === 0 ? (
            <p className="text-sm py-4 text-center opacity-60">{t('starred.noTools')}</p>
          ) : (
            <div className="flex flex-wrap gap-2">
              {agents.map((agent: any) => (
                <button
                  key={agent.name}
                  onClick={() => toggleAgent(agent.name)}
                  className="flex items-center gap-2 px-3 py-2 rounded-lg text-sm transition-all duration-200"
                  style={toolBtnStyle(selectedAgents.has(agent.name))}
                >
                  <ToolIcon name={agent.name} size={16} />
                  {agent.name}
                </button>
              ))}
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setShowPushToolDialog(false)}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              onClick={() => void handlePushToAgents()}
              disabled={pushingToAgents || selectedAgents.size === 0 || agents.length === 0}
            >
              {pushingToAgents ? t('starred.pushingToTools') : t('starred.pushToNTools', { count: selectedAgents.size })}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* HTTP auth dialog */}
      <GlassDialog
        open={showHttpAuthDialog}
        onOpenChange={(next, details) => {
          if (next) return
          // Confirm keeps the pane open until handleAuthRetry finishes: success
          // closes it, failure shows the error below.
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

      {/* Push conflict dialog */}
      <GlassDialog
        open={showPushConflictDialog}
        onOpenChange={(next, details) => {
          if (next) return
          // Overwrite keeps the pane open until handlePushToAgentsForce finishes.
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          setShowPushConflictDialog(false)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertCircle style={{ color: 'var(--color-warning)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.conflictsTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('starred.conflictsDesc')}</GlassDialogDescription>
          <ul className="min-h-0 space-y-1 max-h-40 overflow-y-auto">
            {pushConflicts.map(c => (
              <li
                key={`${c.skillPath}|${c.agentName}`}
                className="text-sm px-3 py-1.5 rounded"
                style={{ background: 'var(--bg-surface)' }}
              >
                {c.skillName} → {c.agentName}
              </li>
            ))}
          </ul>
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => { setShowPushConflictDialog(false); setSelectMode(false); setSelectedPaths(new Set()); setPushConflicts([]) }}>
              {t('starred.skipConflicts')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handlePushToAgentsForce()}>
              {t('starred.overwriteAll')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

function RepoGrid({ repos, loading, repoSkillCounts, updatingRepoURLs, onEnter, onUpdate, onRemove }: {
  repos: any[]
  loading: boolean
  repoSkillCounts: Map<string, number>
  updatingRepoURLs: Set<string>
  onEnter: (url: string) => void
  onUpdate: (url: string) => void
  onRemove: (url: string) => void
}) {
  const { t } = useLanguage()

  const parseRepoMeta = (repo: any) => {
    const source = String(repo?.source ?? '')
    const host = source.includes('/') ? source.split('/')[0] : ''
    const sourceName = source.includes('/') ? source.split('/').slice(1).join('/') : source
    return {
      host,
      displayName: repo?.name || sourceName || repo?.url || '',
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>
        {t('common.loading')}
      </div>
    )
  }

  if (repos.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
        <Star size={32} className="mb-2 opacity-30" />
        <p className="text-sm">{t('starred.emptyTitle')}</p>
        <p className="text-xs mt-1">{t('starred.emptyHint')}</p>
      </div>
    )
  }
  return (
    <div className="grid grid-cols-2 xl:grid-cols-3 gap-4">
      {repos.map((r: any) => {
        const { host, displayName } = parseRepoMeta(r)
        const skillCount = repoSkillCounts.get(r.url) ?? 0
        const isUpdating = updatingRepoURLs.has(r.url)
        return (
        <div
          key={r.url}
          onClick={() => onEnter(r.url)}
          className="card-base p-4 cursor-pointer"
        >
          <div className="flex justify-between items-start mb-2">
            <div className="flex-1 min-w-0 mr-2">
              <span className="font-medium text-sm truncate block" style={{ color: 'var(--text-primary)' }} title={displayName}>{displayName}</span>
              <div className="flex items-center gap-2 mt-1">
                {host && (
                  <span className="text-[11px] px-1.5 py-0.5 rounded" style={{ background: 'var(--bg-elevated)', color: 'var(--text-muted)' }}>
                    {host}
                  </span>
                )}
                <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  {t('starred.skillCount', { count: skillCount })}
                </span>
              </div>
            </div>
            <div className="flex gap-1 shrink-0" onClick={e => e.stopPropagation()}>
              <button
                onClick={() => { void shell.OpenURL(r.source ? `https://${r.source}` : r.url) }}
                className="p-1 rounded transition-colors"
                style={{ color: 'var(--text-muted)' }}
                onMouseEnter={e => { e.currentTarget.style.color = 'var(--accent-primary)' }}
                onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                title={t('starred.openInBrowser')}
              >
                <ExternalLink size={12} />
              </button>
              <button
                onClick={() => onUpdate(r.url)}
                disabled={isUpdating}
                className="p-1 rounded transition-colors"
                style={{ color: 'var(--text-muted)' }}
                onMouseEnter={e => { e.currentTarget.style.color = 'var(--text-primary)' }}
                onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                title={t('starred.updateBtn')}
              >
                <RefreshCw size={12} className={isUpdating ? 'animate-spin' : ''} />
              </button>
              <button
                onClick={() => onRemove(r.url)}
                className="p-1 rounded transition-colors"
                style={{ color: 'var(--text-muted)' }}
                onMouseEnter={e => { e.currentTarget.style.color = 'var(--color-error)' }}
                onMouseLeave={e => { e.currentTarget.style.color = 'var(--text-muted)' }}
                title={t('starred.removeStarred')}
              >
                <Trash2 size={12} />
              </button>
            </div>
          </div>
          {r.syncError ? (
            <p className="text-xs truncate" style={{ color: 'var(--color-error)' }} title={r.syncError}>{r.syncError}</p>
          ) : (
            <>
              <p className="text-xs truncate" style={{ color: 'var(--text-muted)' }} title={r.source || r.url}>{r.source || r.url}</p>
              <p className="text-xs mt-1" style={{ color: 'var(--text-muted)' }}>
                {r.lastSync && r.lastSync !== '0001-01-01T00:00:00Z'
                  ? `${t('starred.syncAt')} ${new Date(r.lastSync).toLocaleString()}`
                  : t('starred.notSynced')}
              </p>
            </>
          )}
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
            pushedAgents={sk.pushedAgents}
            showImported={visibility.includes('imported')}
            showPushedAgents={visibility.includes('pushedAgents')}
            showSelection={selectMode}
            selected={selectedPaths.has(sk.path)}
            onToggle={() => selectMode && onToggle(sk.path)}
          />
        )
      })}
    </div>
  )
}

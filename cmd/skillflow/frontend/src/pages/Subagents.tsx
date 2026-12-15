import { useEffect, useMemo, useState } from 'react'
import { Bot, FolderOpen, RefreshCw, Settings2, Trash2 } from 'lucide-react'
import { GlassButton, GlassTabs } from '@/components/liquid-glass'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { shell } from '../lib/shell'
import SkillListControls from '../components/SkillListControls'
import { useLanguage } from '../contexts/LanguageContext'
import { formatTargetLabel, groupTargetsByHost, isRemoteTargetKey } from '../lib/remoteHosts'
import { matchesKeywordExpression } from '../lib/search'
import { SkillSortOrder } from '../lib/skillList'
import { readListCache, loadListData } from '../lib/listDataCache'
import { ToolIcon } from '../config/toolIcons'
import {
  DeleteSubagent,
  GetSubagentInstallStatus,
  GetSubagentSourceInfo,
  ImportSubagentsFromDir,
  InstallSubagentsToAgents,
  ListSubagentCategories,
  ListSubagentInstallTargets,
  ListSubagents,
  ReadSubagentFile,
  SwitchBuiltinSubagentSource,
  SyncBuiltinSubagentRepo,
  UninstallSubagentsFromAgents,
} from '../lib/backend'

type SubagentItem = {
  name: string
  displayName?: string
  description?: string
  category: string
  color?: string
  emoji?: string
  vibe?: string
  filePath: string
  source?: string
  sourceURL?: string
  createdAt?: string
  updatedAt?: string
}

type InstallTarget = {
  agentName: string
  displayName?: string
  agentKind?: string
  hostId?: string
  hostName?: string
  isLocal?: boolean
  hostState?: string
  dir: string
  dirExists: boolean
}

type StatusState = {
  type: 'success' | 'error'
  message: string
} | null

const defaultCategoryName = 'Default'
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

const agentDisplayName: Record<string, string> = {
  'claude-code': 'Claude Code',
  copilot: 'Copilot',
  antigravity: 'Antigravity',
  opencode: 'OpenCode',
  pi: 'Pi',
  'deepseek-harness': 'DeepSeek Harness',
}

type SubagentSourceInfo = { configLang: string; effectiveLang: string; repoName: string; repoUrl: string } | null

type SubagentsListData = {
  subagents: SubagentItem[]
  categories: string[]
  installTargets: InstallTarget[]
  installStatus: Record<string, string[]>
  sourceInfo: SubagentSourceInfo
}

const SUBAGENTS_LIST_CACHE_KEY = 'subagents.list'

export default function Subagents() {
  const { t, lang } = useLanguage()
  const cachedList = readListCache<SubagentsListData>(SUBAGENTS_LIST_CACHE_KEY)
  const [subagents, setSubagents] = useState<SubagentItem[]>(cachedList?.subagents ?? [])
  const [categories, setCategories] = useState<string[]>(cachedList?.categories ?? [])
  const [installTargets, setInstallTargets] = useState<InstallTarget[]>(cachedList?.installTargets ?? [])
  const [installStatus, setInstallStatus] = useState<Record<string, string[]>>(cachedList?.installStatus ?? {})
  const [selectedCat, setSelectedCat] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [sortOrder, setSortOrder] = useState<SkillSortOrder>('asc')
  const [loading, setLoading] = useState(!cachedList)
  const [loadError, setLoadError] = useState('')
  const [importing, setImporting] = useState(false)
  const [status, setStatus] = useState<StatusState>(null)
  const [syncing, setSyncing] = useState(false)
  const [syncInfo, setSyncInfo] = useState<{ added: number; updated: number; unchanged: number; total: number; error?: string; lang?: string } | null>(null)
  const [sourceInfo, setSourceInfo] = useState<SubagentSourceInfo>(cachedList?.sourceInfo ?? null)
  const [switching, setSwitching] = useState(false)

  const [manageTarget, setManageTarget] = useState<SubagentItem | null>(null)
  const [manageSelection, setManageSelection] = useState<Set<string>>(new Set())
  const [managing, setManaging] = useState(false)

  const [detailTarget, setDetailTarget] = useState<SubagentItem | null>(null)
  const [detailContent, setDetailContent] = useState('')
  const [detailLoading, setDetailLoading] = useState(false)

  const [deleteTarget, setDeleteTarget] = useState<SubagentItem | null>(null)
  const [deleting, setDeleting] = useState(false)

  const load = async (options?: { silent?: boolean }) => {
    if (!options?.silent) setLoading(true)
    try {
      const { data, stale } = await loadListData(SUBAGENTS_LIST_CACHE_KEY, async () => {
        const [items, cats, targets, installMap, info] = await Promise.all([
          ListSubagents(),
          ListSubagentCategories(),
          ListSubagentInstallTargets(),
          GetSubagentInstallStatus(),
          GetSubagentSourceInfo(lang),
        ])
        return {
          subagents: (items ?? []) as SubagentItem[],
          categories: Array.from(new Set([defaultCategoryName, ...((cats ?? []) as string[])])),
          installTargets: (targets ?? []) as InstallTarget[],
          installStatus: (installMap ?? {}) as Record<string, string[]>,
          sourceInfo: (info ?? null) as SubagentSourceInfo,
        }
      })
      if (!stale) {
        setSubagents(data.subagents)
        setCategories(data.categories)
        setInstallTargets(data.installTargets)
        setInstallStatus(data.installStatus)
        setSourceInfo(data.sourceInfo)
        setSelectedCat(current => current && !data.categories.includes(current) ? null : current)
        setLoadError('')
      }
    } catch (e: any) {
      setLoadError(String(e?.message ?? e ?? ''))
    } finally {
      if (!options?.silent) setLoading(false)
    }
  }

  useEffect(() => {
    load(cachedList ? { silent: true } : undefined)
    void syncBuiltin(false)
    // cachedList is read once at mount to pick silent vs. full load
  }, [])

  const refreshStatus = async () => {
    const installMap = await GetSubagentInstallStatus()
    setInstallStatus((installMap ?? {}) as Record<string, string[]>)
  }

  // syncBuiltin clones or fetches the built-in agency-agents repo and imports
  // its agents. When force=false it is throttled to once per 24h via
  // localStorage so switching pages does not trigger repeated fetches.
  const syncBuiltin = async (force: boolean) => {
    if (syncing || switching) return
    if (!force) {
      const last = typeof localStorage !== 'undefined' ? localStorage.getItem('subagentLastSyncAt') : null
      if (last) {
        const age = Date.now() - Number(last)
        if (age < 24 * 60 * 60 * 1000) return
      }
    }
    setSyncing(true)
    setSyncInfo(null)
    try {
      const result = await SyncBuiltinSubagentRepo(lang)
      if (result) {
        setSyncInfo({ added: result.added, updated: result.updated, unchanged: result.unchanged, total: result.total, error: result.syncError, lang: result.lang })
        if (!result.syncError) {
          if (typeof localStorage !== 'undefined') localStorage.setItem('subagentLastSyncAt', String(Date.now()))
          await load()
        }
      }
    } catch (error) {
      setSyncInfo({ added: 0, updated: 0, unchanged: 0, total: 0, error: formatError(error) })
    } finally {
      setSyncing(false)
    }
  }

  // handleSwitchSource pins the built-in source language. "" means auto (follow
  // UI language); "en"/"zh" pins that language. Switching removes cards from
  // the other language's built-in repo and syncs the newly selected source.
  const handleSwitchSource = async (selectedLang: string) => {
    if (switching) return
    if (sourceInfo && sourceInfo.configLang === selectedLang) return
    setSwitching(true)
    setSyncInfo(null)
    setStatus(null)
    try {
      const result = await SwitchBuiltinSubagentSource(selectedLang, lang)
      if (result) {
        setSyncInfo({ added: result.added, updated: result.updated, unchanged: result.unchanged, total: result.total, error: result.syncError, lang: result.lang })
        if (!result.syncError && typeof localStorage !== 'undefined') localStorage.setItem('subagentLastSyncAt', String(Date.now()))
      }
      await load()
    } catch (error) {
      setStatus({ type: 'error', message: formatError(error) })
    } finally {
      setSwitching(false)
    }
  }

  const filteredSubagents = useMemo(() => {
    const items = subagents.filter((item) => selectedCat === null || item.category === selectedCat)
    const searched = search.trim()
      ? items.filter((item) => matchesKeywordExpression(search, [
        item.name,
        item.displayName ?? '',
        item.description ?? '',
        item.category,
        item.vibe ?? '',
      ].join('\n')))
      : items
    return [...searched].sort((left, right) => {
      const result = collator.compare((left.displayName || left.name).trim(), (right.displayName || right.name).trim())
      return sortOrder === 'asc' ? result : -result
    })
  }, [subagents, search, selectedCat, sortOrder])

  const categoryCounts = useMemo(() => subagents.reduce<Record<string, number>>((counts, item) => {
    counts[item.category] = (counts[item.category] ?? 0) + 1
    return counts
  }, {}), [subagents])

  const formatError = (message: unknown) => {
    const raw = String((message as any)?.message ?? message ?? '').trim()
    return raw || t('common.confirm')
  }

  const handleImport = async () => {
    setImporting(true)
    setStatus(null)
    try {
      const dir = await shell.OpenFolderDialog('')
      if (!dir) return
      const source = dir.split(/[\\/]/).filter(Boolean).pop() ?? ''
      const count = await ImportSubagentsFromDir(dir, source)
      if (count > 0) {
        await load()
        setStatus({ type: 'success', message: t('subagents.importedN', { count }) })
      } else {
        setStatus({ type: 'error', message: t('subagents.importNone') })
      }
    } catch (error) {
      setStatus({ type: 'error', message: formatError(error) })
    } finally {
      setImporting(false)
    }
  }

  const openManage = (item: SubagentItem) => {
    setManageTarget(item)
    setManageSelection(new Set(installStatus[item.name] ?? []))
  }

  const handleManageSave = async () => {
    if (!manageTarget) return
    setManaging(true)
    try {
      const selected = installTargets.map(target => target.agentName).filter(name => manageSelection.has(name))
      const unselected = installTargets.map(target => target.agentName).filter(name => !manageSelection.has(name))
      if (unselected.length > 0) {
        await UninstallSubagentsFromAgents([manageTarget.name], unselected)
      }
      if (selected.length > 0) {
        await InstallSubagentsToAgents([manageTarget.name], selected)
      }
      await refreshStatus()
      setManageTarget(null)
      setStatus({ type: 'success', message: t('subagents.manageSaved') })
    } catch (error) {
      setStatus({ type: 'error', message: formatError(error) })
    } finally {
      setManaging(false)
    }
  }

  const openDetail = async (item: SubagentItem) => {
    setDetailTarget(item)
    setDetailContent('')
    setDetailLoading(true)
    try {
      const content = await ReadSubagentFile(item.name)
      setDetailContent((content ?? '') as string)
    } catch {
      setDetailContent('')
    } finally {
      setDetailLoading(false)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await DeleteSubagent(deleteTarget.name)
      await load()
      setDeleteTarget(null)
    } catch (error) {
      setStatus({ type: 'error', message: formatError(error) })
    } finally {
      setDeleting(false)
    }
  }

  const getCategoryStyle = (isActive: boolean) => isActive
    ? {
        background: 'var(--active-surface)',
        color: 'var(--active-text)',
        border: '1px solid var(--active-border)',
        boxShadow: 'var(--active-shadow)',
      }
    : {
        color: 'var(--text-muted)',
        border: '1px solid transparent',
      }

  return (
    <div className="flex h-full overflow-hidden">
      {/* Category panel */}
      <div className="w-48 flex-shrink-0 p-3 flex flex-col gap-0.5" style={{ borderRight: '1px solid var(--border-base)' }}>
        <div
          onClick={() => setSelectedCat(null)}
          className="px-3 py-2 rounded-lg text-sm cursor-pointer transition-all duration-150"
          style={getCategoryStyle(selectedCat === null)}
        >
          {t('category.all')} ({subagents.length})
        </div>
        {categories.map((cat) => (
          <div
            key={cat}
            onClick={() => setSelectedCat(cat)}
            className="px-3 py-2 rounded-lg text-sm cursor-pointer transition-all duration-150 flex items-center justify-between gap-2"
            style={getCategoryStyle(selectedCat === cat)}
          >
            <span className="truncate">{cat}</span>
            <span className="shrink-0 text-[11px]" style={{ color: 'var(--text-muted)' }}>{categoryCounts[cat] ?? 0}</span>
          </div>
        ))}
      </div>

      <div className="flex-1 flex flex-col overflow-hidden">
        <div className="px-6 py-4 flex flex-col gap-4" style={{ borderBottom: '1px solid var(--border-base)' }}>
          <div className="flex items-center gap-3 flex-wrap">
            <h2 className="text-sm font-medium flex items-center gap-2" style={{ color: 'var(--text-primary)' }}>
              <Bot size={14} /> {t('subagents.title')}
            </h2>
            {sourceInfo && (
              <div className={switching || syncing ? 'pointer-events-none opacity-60' : ''}>
                <GlassTabs
                  aria-label={t('subagents.builtinSource')}
                  size="md"
                  value={sourceInfo.configLang ?? ''}
                  onValueChange={value => {
                    if (switching || syncing) return
                    void handleSwitchSource(value ?? '')
                  }}
                  highlightClassName="bg-[var(--bg-elevated)]"
                  options={[
                    { value: '', label: t('subagents.sourceLangAuto') },
                    { value: 'zh', label: t('subagents.sourceLangZh') },
                    { value: 'en', label: t('subagents.sourceLangEn') },
                  ]}
                />
              </div>
            )}
            <div className="flex-1" />
            <div className="flex flex-wrap items-center gap-2">
              <GlassButton
                size="md"
                icon={<RefreshCw className={syncing || switching ? 'animate-spin' : ''} />}
                iconPosition="start"
                onClick={() => syncBuiltin(true)}
                disabled={syncing || switching}
              >
                {syncing || switching ? t('subagents.syncing') : t('subagents.checkUpdates')}
              </GlassButton>
              <GlassButton
                size="md"
                material="tinted"
                className="bg-[var(--btn-primary-bg)] text-white"
                icon={<FolderOpen />}
                iconPosition="start"
                onClick={handleImport}
                disabled={importing}
              >
                {importing ? t('subagents.importing') : t('subagents.import')}
              </GlassButton>
            </div>
          </div>

          <SkillListControls
            search={search}
            onSearchChange={setSearch}
            sortOrder={sortOrder}
            onSortOrderChange={setSortOrder}
            placeholder={t('subagents.searchPlaceholder')}
            resultLabel={t('subagents.showingN', { count: filteredSubagents.length })}
          />

          {(syncing || switching) && (
            <div className="rounded-xl px-3 py-2 text-sm flex items-center gap-2" style={{ background: 'var(--bg-surface)', color: 'var(--text-secondary)', border: '1px solid var(--border-base)' }}>
              <RefreshCw size={13} className="animate-spin" /> {switching ? t('subagents.switching') : t('subagents.syncing')}
            </div>
          )}
          {syncInfo && !syncing && (
            <div
              className="rounded-xl px-3 py-2 text-sm"
              style={syncInfo.error
                ? { background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }
                : (syncInfo.added + syncInfo.updated > 0
                  ? { background: 'rgba(64, 181, 138, 0.12)', color: 'var(--color-success)', border: '1px solid rgba(64, 181, 138, 0.24)' }
                  : { background: 'var(--bg-surface)', color: 'var(--text-muted)', border: '1px solid var(--border-base)' })}
            >
              {syncInfo.error
                ? t('subagents.syncFailed', { error: syncInfo.error })
                : (syncInfo.added + syncInfo.updated > 0
                  ? t('subagents.syncSuccess', { added: syncInfo.added, updated: syncInfo.updated, unchanged: syncInfo.unchanged })
                  : t('subagents.syncUpToDate', { total: syncInfo.total }))}
            </div>
          )}
          {status && (
            <div
              className="rounded-xl px-3 py-2 text-sm"
              style={status.type === 'success'
                ? { background: 'rgba(64, 181, 138, 0.12)', color: 'var(--color-success)', border: '1px solid rgba(64, 181, 138, 0.24)' }
                : { background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}
            >
              {status.message}
            </div>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-6">
          {loadError && subagents.length === 0 && !loading ? (
            <div className="flex flex-col items-center justify-center h-48 gap-3" style={{ color: 'var(--text-muted)' }}>
              <p className="text-sm">{t('common.loadFailed')}{loadError ? `: ${loadError}` : ''}</p>
              <GlassButton size="sm" onClick={() => { void load() }}>{t('common.retry')}</GlassButton>
            </div>
          ) : loading ? (
            <div className="flex items-center justify-center h-32 text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>
          ) : filteredSubagents.length === 0 ? (
            <div className="flex flex-col items-center justify-center h-48" style={{ color: 'var(--text-muted)' }}>
              <Bot size={32} className="mb-2 opacity-30" />
              <p className="text-sm">{subagents.length === 0 ? t('subagents.emptyTitle') : t('subagents.noMatch')}</p>
              {subagents.length === 0 && (
                <p className="mt-1 text-xs">{t('subagents.emptyDesc')}</p>
              )}
            </div>
          ) : (
            <div className="grid gap-4 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
              {filteredSubagents.map((item) => (
                <SubagentCard
                  key={item.name}
                  item={item}
                  installedAgents={installStatus[item.name] ?? []}
                  onOpen={() => { void openDetail(item) }}
                  onManage={() => openManage(item)}
                  onDelete={() => setDeleteTarget(item)}
                />
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Manage install dialog */}
      <GlassDialog
        open={manageTarget !== null}
        dismissible={!managing}
        onOpenChange={(next, details) => {
          if (next) return
          // The pane is fully controlled by the parent: Save keeps it open until
          // handleManageSave finishes (success closes it, failure keeps it up).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!managing) setManageTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(440px,calc(100%-2rem))]">
          <GlassDialogTitle>{t('subagents.manageTitle')}</GlassDialogTitle>
          {manageTarget && (
            <>
              <p className="text-sm font-medium">
                {manageTarget.emoji ? `${manageTarget.emoji} ` : ''}{manageTarget.displayName || manageTarget.name}
              </p>
              <GlassDialogDescription>{t('subagents.manageDesc')}</GlassDialogDescription>
              {installTargets.length === 0 ? (
                <p className="text-sm" style={{ color: 'var(--color-warning)' }}>{t('subagents.emptyTargets')}</p>
              ) : (
                <div className="min-h-0 flex flex-col gap-2 overflow-y-auto">
                  {(() => {
                    const groups = groupTargetsByHost(installTargets, t('remoteHosts.localHost'))
                    const showHeaders = groups.some(g => !g.isLocal)
                    return groups.map(group => (
                      <div key={group.hostId} className="flex flex-col gap-1">
                        {showHeaders && (
                          <div className="flex items-center justify-between px-1 pt-1 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                            <span>{group.hostName}</span>
                          </div>
                        )}
                        {group.items.map((target) => {
                          const checked = manageSelection.has(target.agentName)
                          const iconKey = target.agentKind || target.displayName || target.agentName
                          const label = agentDisplayName[iconKey] ?? target.displayName ?? target.agentName
                          const setTarget = (next: boolean) => {
                            setManageSelection(prev => {
                              const nextSet = new Set(prev)
                              if (next) nextSet.add(target.agentName)
                              else nextSet.delete(target.agentName)
                              return nextSet
                            })
                          }
                          return (
                            <div
                              key={target.agentName}
                              onClick={() => { if (!managing) setTarget(!checked) }}
                              className="flex items-center gap-3 px-3 py-2 rounded-lg text-sm cursor-pointer"
                              style={{ background: 'var(--bg-base)', border: '1px solid var(--border-base)', color: 'var(--text-primary)' }}
                            >
                              <ToolIcon name={iconKey} size={22} />
                              <span onClick={event => event.stopPropagation()}>
                                <Checkbox
                                  size="sm"
                                  label={label}
                                  checked={checked}
                                  disabled={managing}
                                  onChange={setTarget}
                                />
                              </span>
                              <span className="flex-1" />
                              <span className="shrink-0 text-[10px] truncate max-w-[140px]" style={{ color: 'var(--text-muted)' }} title={target.dir}>{target.dir}</span>
                            </div>
                          )
                        })}
                      </div>
                    ))
                  })()}
                </div>
              )}
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setManageTarget(null)} disabled={managing}>
                  {t('common.cancel')}
                </GlassDialogClose>
                <GlassDialogClose variant="solid" onClick={() => void handleManageSave()} disabled={managing || installTargets.length === 0}>
                  {managing ? t('subagents.saving') : t('common.confirm')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Detail dialog */}
      <GlassDialog open={detailTarget !== null} onOpenChange={next => { if (!next) setDetailTarget(null) }}>
        <GlassDialogContent className="w-[min(560px,calc(100%-2rem))]">
          {detailTarget && (
            <>
              <GlassDialogTitle>
                {detailTarget.emoji ? `${detailTarget.emoji} ` : ''}{detailTarget.displayName || detailTarget.name}
              </GlassDialogTitle>
              <GlassDialogDescription>
                {detailTarget.name} · {detailTarget.category}{detailTarget.source ? ` · ${detailTarget.source}` : ''}
              </GlassDialogDescription>
              {detailTarget.description && (
                <p className="text-xs opacity-80">{detailTarget.description}</p>
              )}
              {detailTarget.vibe && (
                <p className="text-xs italic opacity-60">{detailTarget.vibe}</p>
              )}
              <div
                className="min-h-0 rounded-xl px-3 py-2 max-h-80 overflow-y-auto"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                {detailLoading
                  ? <p className="text-xs opacity-60">{t('common.loading')}</p>
                  : <pre className="text-[11px] whitespace-pre-wrap break-all" style={{ color: 'var(--text-secondary)' }}>{detailContent}</pre>}
              </div>
              <GlassDialogFooter>
                <GlassDialogClose onClick={() => setDetailTarget(null)}>{t('common.close')}</GlassDialogClose>
                <GlassDialogClose variant="solid" onClick={() => { setDetailTarget(null); openManage(detailTarget) }}>
                  {t('subagents.manage')}
                </GlassDialogClose>
              </GlassDialogFooter>
            </>
          )}
        </GlassDialogContent>
      </GlassDialog>

      {/* Delete confirm dialog */}
      <GlassDialog
        open={deleteTarget !== null}
        dismissible={!deleting}
        onOpenChange={(next, details) => {
          if (next) return
          // Delete keeps the pane open until handleDelete finishes: success closes
          // it, failure leaves it up with the error banner behind it.
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!deleting) setDeleteTarget(null)
        }}
      >
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <Trash2 style={{ color: 'var(--color-error)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('subagents.deleteConfirmTitle')}</GlassDialogTitle>
          <GlassDialogDescription>{t('subagents.deleteConfirmDesc')}</GlassDialogDescription>
          {deleteTarget && (
            <div className="rounded-xl px-3 py-3 text-sm" style={{ background: 'var(--bg-base)', color: 'var(--text-primary)', border: '1px solid var(--border-base)' }}>
              <div className="font-medium mb-1">{deleteTarget.emoji ? `${deleteTarget.emoji} ` : ''}{deleteTarget.displayName || deleteTarget.name}</div>
              {deleteTarget.description && (
                <div className="text-xs opacity-60">{deleteTarget.description}</div>
              )}
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose onClick={() => setDeleteTarget(null)} disabled={deleting}>
              {t('common.cancel')}
            </GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => void handleDelete()} disabled={deleting}>
              {deleting ? t('common.loading') : t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

type SubagentCardProps = {
  item: SubagentItem
  installedAgents: string[]
  onOpen: () => void
  onManage: () => void
  onDelete: () => void
}

function SubagentCard({ item, installedAgents, onOpen, onManage, onDelete }: SubagentCardProps) {
  const { t } = useLanguage()
  const installedSet = new Set(installedAgents)
  const stopActionPointer = (event: React.PointerEvent<HTMLButtonElement>) => {
    event.stopPropagation()
  }
  return (
    <div
      onClick={onOpen}
      title={item.description ? `${item.displayName || item.name}\n${item.description}` : (item.displayName || item.name)}
      className="card-base relative flex min-h-[118px] flex-col p-4 group cursor-pointer"
    >
      <div className="min-w-0 pr-5">
        <p className="truncate text-sm font-medium" style={{ color: 'var(--text-primary)' }}>
          {item.emoji ? `${item.emoji} ` : ''}{item.displayName || item.name}
        </p>
        {item.description ? (
          <p className="mt-1 line-clamp-2 text-[11px]" style={{ color: 'var(--text-secondary)' }}>{item.description}</p>
        ) : (
          <div className="mt-1 h-[16px]" />
        )}
      </div>

      <div className="mt-auto flex min-w-0 items-center gap-2 pt-3">
        <span className="max-w-[96px] shrink-0 truncate rounded px-1.5 py-0.5 text-[10px]" style={{ color: 'var(--text-muted)', background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
          {item.category}
        </span>
        <div className="flex items-center gap-1 min-w-0">
          {installedAgents.slice(0, 4).map((agentName) => {
            const remote = isRemoteTargetKey(agentName)
            const tooltip = remote ? formatTargetLabel(agentName) : (agentDisplayName[agentName] ?? agentName)
            return (
              <span key={agentName} title={tooltip} className="relative inline-flex shrink-0">
                <ToolIcon name={agentName} size={16} />
                {remote && (
                  <span
                    className="absolute -bottom-0.5 -right-0.5 w-1.5 h-1.5 rounded-full ring-1 ring-[var(--bg-surface)]"
                    style={{ background: 'var(--accent-primary)' }}
                  />
                )}
              </span>
            )
          })}
          {installedAgents.length === 0 && (
            <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>{t('subagents.notInstalled')}</span>
          )}
        </div>
        <button
          type="button"
          onPointerDown={stopActionPointer}
          onClick={(event) => {
            event.stopPropagation()
            onManage()
          }}
          title={t('subagents.manage')}
          className="ml-auto shrink-0 rounded p-1 opacity-0 transition-opacity group-hover:opacity-100"
          style={{ color: 'var(--accent-primary)' }}
        >
          <Settings2 size={12} />
        </button>
        <button
          type="button"
          onPointerDown={stopActionPointer}
          onClick={(event) => {
            event.stopPropagation()
            onDelete()
          }}
          title={t('common.delete')}
          className="shrink-0 rounded p-1 opacity-0 transition-opacity group-hover:opacity-100"
          style={{ color: 'var(--color-error)' }}
        >
          <Trash2 size={12} />
        </button>
        {installedSet.size > 0 && (
          <span className="shrink-0 w-1.5 h-1.5 rounded-full" style={{ background: 'var(--color-success)', boxShadow: '0 0 4px var(--color-success)' }} title={t('subagents.installedBadge')} />
        )}
      </div>
    </div>
  )
}

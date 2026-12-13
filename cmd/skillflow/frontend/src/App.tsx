import { lazy, Suspense, useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes, NavLink, useLocation } from 'react-router-dom'
import { AnimatePresence, motion } from 'framer-motion'
import { Package, Cloud, Settings, Star, Download, RefreshCw, AlertTriangle, MessageSquareWarning, Wrench, Palette, Languages, FileText, Brain, Bot, Plug } from 'lucide-react'
import wordmarkIcon from './assets/branding/skillflow-wordmark-icon.png'
import { isWeb, register, shell } from './lib/shell'
import Login from './pages/Login'
import ServerDirectoryPicker from './components/ServerDirectoryPicker'
import { main } from '../wailsjs/go/models'
import { ThemeProvider, useThemeContext } from './contexts/ThemeContext'
import { LanguageProvider, useLanguage } from './contexts/LanguageContext'
import { SkillStatusVisibilityProvider } from './contexts/SkillStatusVisibilityContext'
import type { Translations } from './i18n'
import { THEME_LABELS, getNextTheme } from './hooks/useTheme'
import { GlassButton } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassToaster } from '@/components/liquid-glass/glass-toast'
import { pageVariants } from './lib/motionVariants'
import { subscribeToEvents } from './lib/wailsEvents'
import { GetGitConflictPending, ResolveGitConflict, SetSkippedUpdateVersion } from './lib/backend'

type UpdateDialogState = 'idle' | 'available' | 'downloading' | 'ready_to_restart' | 'download_failed'

type GitConflictInfo = {
  message: string
  files: string[]
}

const feedbackIssueURL = 'https://github.com/shinerio/skillflow/issues/new/choose'

// Shared importers so navigation can prefetch a page's chunk before the
// route actually renders it (no Suspense "loading" flash on first visit).
const pageImporters = {
  dashboard: () => import('./pages/Dashboard'),
  backup: () => import('./pages/Backup'),
  settings: () => import('./pages/Settings'),
  starred: () => import('./pages/StarredRepos'),
  tools: () => import('./pages/ToolSkills'),
  prompts: () => import('./pages/Prompts'),
  memory: () => import('./pages/Memory'),
  subagents: () => import('./pages/Subagents'),
  mcp: () => import('./pages/MCP'),
}
type PageKey = keyof typeof pageImporters

const Dashboard = lazy(pageImporters.dashboard)
const Backup = lazy(pageImporters.backup)
const SettingsPage = lazy(pageImporters.settings)
const StarredRepos = lazy(pageImporters.starred)
const ToolSkills = lazy(pageImporters.tools)
const Prompts = lazy(pageImporters.prompts)
const Memory = lazy(pageImporters.memory)
const Subagents = lazy(pageImporters.subagents)
const MCP = lazy(pageImporters.mcp)

const prefetchedPages = new Set<PageKey>()
function prefetchPage(key: PageKey) {
  if (prefetchedPages.has(key)) return
  prefetchedPages.add(key)
  void pageImporters[key]().catch(() => { prefetchedPages.delete(key) })
}

function parseConflictPayload(data: string): GitConflictInfo {
  try {
    const parsed = JSON.parse(data)
    if (typeof parsed === 'string') return { message: parsed, files: [] }
    return {
      message: parsed?.message ?? '',
      files: Array.isArray(parsed?.files) ? parsed.files.filter((f: any) => typeof f === 'string' && f.trim() !== '') : [],
    }
  } catch {
    return { message: data, files: [] }
  }
}

function parseAppUpdatePayload(data: unknown): main.AppUpdateInfo {
  return main.AppUpdateInfo.createFrom(data)
}

function AppContent() {
  const { t, lang, setLang } = useLanguage()
  const { theme, cycleTheme } = useThemeContext()
  const [authenticated, setAuthenticated] = useState(!isWeb)
  const [noTokenBanner, setNoTokenBanner] = useState(false)
  const [dialogState, setDialogState] = useState<UpdateDialogState>('idle')
  const [updateInfo, setUpdateInfo] = useState<main.AppUpdateInfo | null>(null)

  const [conflictOpen, setConflictOpen] = useState(false)
  const [conflictInfo, setConflictInfo] = useState<GitConflictInfo>({ message: '', files: [] })
  const [resolveError, setResolveError] = useState('')
  const nextTheme = getNextTheme(theme)

  useEffect(() => {
    if (!isWeb) return
    const checkSession = async () => {
      try {
        const response = await fetch('/api/session', { credentials: 'same-origin' })
        const payload = await response.json()
        // GET /api/session wraps state in ServiceResponse.Result, not at the top level.
        const session = payload?.result ?? payload
        setAuthenticated(Boolean(session?.authenticated))
        setNoTokenBanner(session?.source === 'none' && session?.loopbackOnly)
      } catch {
        setAuthenticated(false)
      }
    }
    void checkSession()
    const onUnauthorized = () => setAuthenticated(false)
    window.addEventListener('skillflow:unauthorized', onUnauthorized)
    return () => window.removeEventListener('skillflow:unauthorized', onUnauthorized)
  }, [])

  const handleResolve = async (useLocal: boolean) => {
    setResolveError('')
    try {
      await ResolveGitConflict(useLocal)
      setConflictOpen(false)
    } catch (e: any) {
      setResolveError(String(e?.message ?? e ?? t('common.confirm')))
      // Rethrow so the GlassDialogClose action keeps the pane open on failure.
      throw e
    }
  }

  const handleOpenBackupDir = async () => {
    setResolveError('')
    try {
      await shell.OpenGitBackupDir()
    } catch (e: any) {
      setResolveError(String(e?.message ?? e ?? t('common.confirm')))
    }
  }

  useEffect(() => {
    const cleanup = subscribeToEvents(register, [
      ['app.update.available', (data: unknown) => {
        setUpdateInfo(parseAppUpdatePayload(data))
        setDialogState('available')
      }],
      ['app.update.download.done', () => {
        setDialogState('ready_to_restart')
      }],
      ['app.update.download.fail', () => {
        setDialogState('download_failed')
      }],
      ['git.conflict', (data: string) => {
        setConflictInfo(parseConflictPayload(data))
        setResolveError('')
        setConflictOpen(true)
      }],
    ])
    GetGitConflictPending().then(pending => { if (pending) setConflictOpen(true) })

    return cleanup
  }, [])

  // Warm the remaining page chunks while the app is idle so the first
  // navigation to any tab does not wait on a cold import.
  useEffect(() => {
    const prefetchAll = () => { (Object.keys(pageImporters) as PageKey[]).forEach(prefetchPage) }
    const idle = (window as any).requestIdleCallback as
      | ((cb: () => void, opts?: { timeout: number }) => number)
      | undefined
    if (idle) {
      const handle = idle(prefetchAll, { timeout: 3000 })
      return () => { (window as any).cancelIdleCallback?.(handle) }
    }
    const timer = setTimeout(prefetchAll, 1500)
    return () => clearTimeout(timer)
  }, [])

  const handleDownload = () => {
    if (!updateInfo?.downloadUrl) return
    setDialogState('downloading')
    void shell.DownloadAppUpdate(updateInfo.downloadUrl)
  }

  const handleRestart = () => {
    void shell.ApplyAppUpdate()
  }

  const handleSkip = async () => {
    if (updateInfo?.latestVersion) {
      await SetSkippedUpdateVersion(updateInfo.latestVersion)
    }
    setDialogState('idle')
  }

  const handleOpenRelease = () => {
    const releaseURL = updateInfo?.releaseUrl || 'https://github.com/shinerio/SkillFlow/releases/latest'
    void shell.OpenURL(releaseURL)
    setDialogState('idle')
  }

  if (isWeb && !authenticated) return <Login />

  return (
    <div
      className="flex h-screen flex-col relative"
      style={{ background: 'var(--app-shell)', color: 'var(--text-primary)' }}
    >
      {isWeb && <ServerDirectoryPicker />}
      {noTokenBanner && (
        <div className="px-4 py-1.5 text-center text-xs" style={{ background: 'var(--bg-surface)', color: 'var(--color-warning)' }}>
          {t('web.banner.noToken')}
        </div>
      )}
      {/* Git conflict dialog */}
      <GlassDialog open={conflictOpen} onOpenChange={open => { if (!open) setConflictOpen(false) }}>
        <GlassDialogContent className="w-[min(32rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertTriangle style={{ color: 'var(--color-warning)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('conflict.title')}</GlassDialogTitle>
          <GlassDialogDescription>{t('conflict.desc')}</GlassDialogDescription>
          <div className="flex min-h-0 flex-col gap-3 overflow-y-auto">
            {conflictInfo.files.length > 0 && (
              <div>
                <p className="text-xs mb-1.5 opacity-60">{t('conflict.filesLabel', { count: conflictInfo.files.length })}</p>
                <div
                  className="max-h-28 overflow-y-auto rounded-lg px-2 py-1.5"
                  style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
                >
                  {conflictInfo.files.slice(0, 30).map((f, i) => (
                    <div key={`${f}-${i}`} className="font-mono text-[11px] truncate" style={{ color: 'var(--text-secondary)' }}>{f}</div>
                  ))}
                  {conflictInfo.files.length > 30 && (
                    <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>{t('conflict.moreFiles', { count: conflictInfo.files.length - 30 })}</div>
                  )}
                </div>
              </div>
            )}
            {conflictInfo.message && (
              <div
                className="rounded-lg px-2 py-1.5"
                style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
              >
                <p className="text-[11px] mb-1 opacity-60">{t('conflict.output')}</p>
                <pre className="text-[11px] whitespace-pre-wrap break-all max-h-20 overflow-y-auto" style={{ color: 'var(--text-secondary)' }}>{conflictInfo.message}</pre>
              </div>
            )}
            <ul className="text-xs list-disc list-inside space-y-1 opacity-70">
              <li><span className="font-medium">{t('conflict.keepLocal')}</span> — {t('conflict.keepLocalDesc')}</li>
              <li><span className="font-medium">{t('conflict.keepRemote')}</span> — {t('conflict.keepRemoteDesc')}</li>
              <li><span className="font-medium">{t('conflict.manual')}</span> — {t('conflict.manualDesc')}</li>
            </ul>
            {resolveError && (
              <p
                className="text-xs rounded-lg px-3 py-2 break-all"
                style={{ color: 'var(--color-error)', background: 'rgba(248,113,113,0.1)', border: '1px solid rgba(248,113,113,0.3)' }}
              >{resolveError}</p>
            )}
          </div>
          <GlassDialogFooter>
            <GlassDialogClose onClick={handleOpenBackupDir}>{t('conflict.manual')}</GlassDialogClose>
            <GlassDialogClose action={() => handleResolve(false)}>{t('conflict.keepRemote')}</GlassDialogClose>
            <GlassDialogClose variant="solid" action={() => handleResolve(true)}>{t('conflict.keepLocal')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      {/* Update dialog */}
      <GlassDialog
        open={dialogState !== 'idle'}
        dismissible={dialogState !== 'downloading'}
        onOpenChange={open => { if (!open) setDialogState('idle') }}
      >
        <UpdateDialogContent
          state={dialogState}
          info={updateInfo}
          onDownload={handleDownload}
          onRestart={handleRestart}
          onOpenRelease={handleOpenRelease}
          onSkip={handleSkip}
          t={t}
        />
      </GlassDialog>

      <div className="flex flex-1 overflow-hidden relative">
        {/* Sidebar */}
        <aside
          className="w-56 flex flex-col p-4 gap-1 relative"
          style={{
            background: 'var(--bg-surface)',
            borderRight: '1px solid var(--sidebar-border)',
          }}
        >
          {/* Top glow divider */}
          <div
            className="absolute top-0 left-0 right-0 h-px"
            style={{ background: 'linear-gradient(90deg, transparent, var(--shell-divider), transparent)', opacity: 0.9 }}
          />
          <div className="mb-6 flex items-center justify-between gap-2">
            <h1
              className="inline-flex min-w-0 items-center gap-2 text-[16px] font-semibold tracking-[0.02em]"
              style={{ color: 'var(--brand-color)', textShadow: 'var(--brand-shadow)' }}
            >
              <img
                src={wordmarkIcon}
                alt="SkillFlow"
                className="h-[1.22em] w-auto shrink-0 select-none"
                draggable={false}
              />
              SkillFlow
            </h1>
            <div className="flex items-center gap-2">
              <GlassButton
                size="sm"
                material="tinted"
                className="w-8 !px-0 bg-[var(--bg-overlay)] text-[var(--text-muted)]"
                aria-label={t('nav.switchLangTitle')}
                title={t('nav.switchLangTitle')}
                onClick={() => setLang(lang === 'zh' ? 'en' : 'zh')}
                icon={<Languages />}
              />
              <GlassButton
                size="sm"
                material="tinted"
                className="w-8 !px-0 bg-[var(--bg-overlay)] text-[var(--text-muted)]"
                aria-label={t('nav.switchThemeTitle', { theme: THEME_LABELS[nextTheme] })}
                title={t('nav.switchThemeTitle', { theme: THEME_LABELS[nextTheme] })}
                onClick={cycleTheme}
                icon={<Palette />}
              />
            </div>
          </div>
          <NavItem to="/tools" icon={<Wrench size={16} />} label={t('nav.myTools')} end={false} pageKey="tools" />
          <NavItem to="/" icon={<Package size={16} />} label={t('nav.mySkills')} pageKey="dashboard" />
          <NavItem to="/memory" icon={<Brain size={16} />} label={t('nav.myMemory')} pageKey="memory" />
          <NavItem to="/mcp" icon={<Plug size={16} />} label={t('nav.myMCP')} end={false} pageKey="mcp" />
          <NavItem to="/subagents" icon={<Bot size={16} />} label={t('nav.mySubagents')} end={false} pageKey="subagents" />
          <NavItem to="/prompts" icon={<FileText size={16} />} label={t('nav.myPrompts')} pageKey="prompts" />
          <NavItem to="/starred" icon={<Star size={16} />} label={t('nav.starred')} end={false} pageKey="starred" />
          <div className="flex-1" />
          <div className="flex flex-col gap-1">
            <NavItem to="/backup" icon={<Cloud size={16} />} label={t('nav.backup')} pageKey="backup" />
            <NavItem to="/settings" icon={<Settings size={16} />} label={t('nav.settings')} pageKey="settings" />
            <button
              onClick={() => { void shell.OpenURL(feedbackIssueURL) }}
              className="flex items-center gap-2 px-3 py-2 rounded-lg text-sm transition-colors"
              style={{ color: 'var(--text-muted)' }}
              onMouseEnter={e => {
                e.currentTarget.style.backgroundColor = 'var(--bg-hover)'
                e.currentTarget.style.color = 'var(--text-primary)'
              }}
              onMouseLeave={e => {
                e.currentTarget.style.backgroundColor = ''
                e.currentTarget.style.color = 'var(--text-muted)'
              }}
            >
              <MessageSquareWarning size={16} />
              {t('nav.feedback')}
            </button>
          </div>
        </aside>

        {/* Main content with page transitions */}
        <main className="flex-1 overflow-auto relative">
          <AnimatedRoutes />
        </main>
      </div>
      <GlassToaster
        aria-label={t('toast.ariaLabel')}
        title={t('toast.ariaLabel')}
        labels={{ less: t('toast.showLess'), clear: t('toast.clear') }}
      />
    </div>
  )
}

function AnimatedRoutes() {
  const location = useLocation()
  const { t } = useLanguage()
  return (
    <AnimatePresence mode="wait">
      <motion.div
        key={location.pathname}
        variants={pageVariants}
        initial="initial"
        animate="animate"
        exit="exit"
        className="h-full"
      >
        <Suspense
          fallback={(
            <div className="flex h-full items-center justify-center text-sm" style={{ color: 'var(--text-muted)' }}>
              {t('common.loading')}
            </div>
          )}
        >
          <Routes location={location}>
            <Route path="/" element={<Dashboard />} />
            <Route path="/sync/push" element={<Navigate to="/" replace />} />
            <Route path="/sync/pull" element={<Navigate to="/tools" replace />} />
            <Route path="/backup" element={<Backup />} />
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="/starred" element={<StarredRepos />} />
            <Route path="/starred/:kind" element={<StarredRepos />} />
            <Route path="/starred/:kind/:repoEncoded" element={<StarredRepos />} />
            <Route path="/tools" element={<ToolSkills />} />
            <Route path="/prompts" element={<Prompts />} />
            <Route path="/memory" element={<Memory />} />
            <Route path="/subagents" element={<Subagents />} />
            <Route path="/mcp" element={<MCP />} />
          </Routes>
        </Suspense>
      </motion.div>
    </AnimatePresence>
  )
}

export default function App() {
  return (
    <LanguageProvider>
      <ThemeProvider>
        <SkillStatusVisibilityProvider>
          <BrowserRouter>
            <AppContent />
          </BrowserRouter>
        </SkillStatusVisibilityProvider>
      </ThemeProvider>
    </LanguageProvider>
  )
}

interface UpdateDialogContentProps {
  state: UpdateDialogState
  info: main.AppUpdateInfo | null
  onDownload: () => void
  onRestart: () => void
  onOpenRelease: () => void
  onSkip: () => void
  t: (key: keyof Translations, vars?: Record<string, string | number>) => string
}

function UpdateDialogContent({ state, info, onDownload, onRestart, onOpenRelease, onSkip, t }: UpdateDialogContentProps) {
  return (
    <GlassDialogContent>
      <GlassDialogIcon>
        <Download style={{ color: 'var(--accent-primary)' }} />
      </GlassDialogIcon>
      <GlassDialogTitle>
        {state === 'ready_to_restart' ? t('update.ready') : state === 'download_failed' ? t('update.failed') : t('update.newVersion')}
      </GlassDialogTitle>

      {(state === 'available' || state === 'downloading') && (
        <>
          <GlassDialogDescription>
            {t('update.latestLabel')}<span className="font-mono font-medium">{info?.latestVersion}</span>
            {' · '}
            {t('update.currentLabel')}<span className="font-mono">{info?.currentVersion}</span>
          </GlassDialogDescription>
          {info?.releaseNotes && (
            <div
              className="min-h-0 rounded-lg px-3 py-2 max-h-32 overflow-y-auto"
              style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}
            >
              <p className="text-[11px] mb-1 opacity-60">{t('update.notes')}</p>
              <pre className="text-xs whitespace-pre-wrap break-all opacity-80">{info.releaseNotes}</pre>
            </div>
          )}
        </>
      )}

      {state === 'downloading' && (
        <>
          <div className="flex items-center gap-2 text-sm opacity-80">
            <RefreshCw size={14} className="animate-spin" style={{ color: 'var(--accent-primary)' }} />
            <span>{t('update.downloading', { version: info?.latestVersion ?? '' })}</span>
          </div>
          <p className="text-xs opacity-60">{t('update.downloadHint')}</p>
        </>
      )}

      {state === 'ready_to_restart' && (
        <GlassDialogDescription>{t('update.restartDesc')}</GlassDialogDescription>
      )}

      {state === 'download_failed' && (
        <GlassDialogDescription>{t('update.downloadFailDesc')}</GlassDialogDescription>
      )}

      {state === 'available' && (
        <p className="text-xs opacity-60">{t('update.skipHint')}</p>
      )}

      {state === 'available' && (
        <GlassDialogFooter>
          <GlassDialogClose onClick={onSkip}>{t('update.skip')}</GlassDialogClose>
          <GlassDialogClose onClick={onOpenRelease}>{t('update.openRelease')}</GlassDialogClose>
          {info?.canAutoUpdate && (
            <GlassDialogClose variant="solid" onClick={onDownload}>{t('update.download')}</GlassDialogClose>
          )}
        </GlassDialogFooter>
      )}

      {state === 'ready_to_restart' && (
        <GlassDialogFooter>
          <GlassDialogClose>{t('update.restartLater')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={onRestart}>{t('update.restartNow')}</GlassDialogClose>
        </GlassDialogFooter>
      )}

      {state === 'download_failed' && (
        <GlassDialogFooter>
          <GlassDialogClose>{t('common.close')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={onOpenRelease}>{t('update.goDownload')}</GlassDialogClose>
        </GlassDialogFooter>
      )}
    </GlassDialogContent>
  )
}

function NavItem({ to, icon, label, end = true, pageKey }: { to: string; icon: React.ReactNode; label: string; end?: boolean; pageKey?: PageKey }) {
  return (
    <NavLink
      to={to}
      end={end}
      className={({ isActive }) =>
        `flex items-center gap-2 px-3 py-2 rounded-lg text-sm transition-all duration-200 ${
          isActive ? 'nav-active' : 'nav-inactive'
        }`
      }
      style={({ isActive }) => isActive ? {
        backgroundColor: 'var(--active-surface)',
        color: 'var(--active-text)',
        border: '1px solid var(--active-border)',
        boxShadow: 'var(--active-shadow)',
      } : {
        color: 'var(--text-muted)',
        border: '1px solid transparent',
      }}
      onMouseEnter={e => {
        if (pageKey) prefetchPage(pageKey)
        const el = e.currentTarget
        if (!el.classList.contains('nav-active')) {
          el.style.backgroundColor = 'var(--bg-hover)'
          el.style.color = 'var(--text-primary)'
        }
      }}
      onMouseLeave={e => {
        const el = e.currentTarget
        if (!el.classList.contains('nav-active')) {
          el.style.backgroundColor = ''
          el.style.color = 'var(--text-muted)'
        }
      }}
    >
      {icon}
      {label}
    </NavLink>
  )
}

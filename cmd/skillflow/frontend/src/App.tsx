import { Component, lazy, Suspense, useEffect, useState, type ReactNode } from 'react'
import { BrowserRouter, Navigate, Route, Routes, NavLink, useLocation } from 'react-router-dom'
import { AnimatePresence, MotionConfig, motion } from 'framer-motion'
import {
  AlertTriangle,
  Bot,
  BrainCircuit,
  Check,
  Cloud,
  Cpu,
  Download,
  Languages,
  Layers,
  MessageSquareWarning,
  Palette,
  PlugZap,
  RefreshCw,
  Settings,
  Star,
  TerminalSquare,
  UserRoundCog,
  Webhook,
} from 'lucide-react'
import wordmarkIcon from './assets/branding/skillflow-wordmark-icon.png'
import { isWeb, register, shell } from './lib/shell'
import Login from './pages/Login'
import ServerDirectoryPicker from './components/ServerDirectoryPicker'
import { main } from '../wailsjs/go/models'
import { ThemeProvider, useThemeContext } from './contexts/ThemeContext'
import { LanguageProvider, useLanguage } from './contexts/LanguageContext'
import { SkillStatusVisibilityProvider } from './contexts/SkillStatusVisibilityContext'
import type { Translations } from './i18n'
import { THEMES, THEME_LABELS, THEME_SWATCHES } from './hooks/useTheme'
import { GlassButton } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassMenu, GlassMenuContent, GlassMenuItem, GlassMenuTrigger } from '@/components/liquid-glass/glass-menu'
import { GlassToaster } from '@/components/liquid-glass/glass-toast'
import { navPillTransition, pageVariants } from './lib/motionVariants'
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
  personas: () => import('./pages/Personas'),
  mcp: () => import('./pages/MCP'),
  hooks: () => import('./pages/Hooks'),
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
const Personas = lazy(pageImporters.personas)
const MCP = lazy(pageImporters.mcp)
const Hooks = lazy(pageImporters.hooks)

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
  const { theme, setTheme } = useThemeContext()
  const [authenticated, setAuthenticated] = useState(!isWeb)
  const [sessionSource, setSessionSource] = useState('')
  const [noTokenBanner, setNoTokenBanner] = useState(false)
  const [dialogState, setDialogState] = useState<UpdateDialogState>('idle')
  const [updateInfo, setUpdateInfo] = useState<main.AppUpdateInfo | null>(null)

  const [conflictOpen, setConflictOpen] = useState(false)
  const [conflictInfo, setConflictInfo] = useState<GitConflictInfo>({ message: '', files: [] })
  const [resolveError, setResolveError] = useState('')

  useEffect(() => {
    if (!isWeb) return
    const checkSession = async () => {
      try {
        const response = await fetch('/api/session', { credentials: 'same-origin' })
        const payload = await response.json()
        // GET /api/session wraps state in ServiceResponse.Result, not at the top level.
        const session = payload?.result ?? payload
        setAuthenticated(Boolean(session?.authenticated))
        setSessionSource(String(session?.source ?? ''))
        setNoTokenBanner((session?.source === '' || session?.source === 'none') && Boolean(session?.loopbackOnly))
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

  if (isWeb && !authenticated) return <Login source={sessionSource} />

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
          className="w-56 flex flex-col p-3.5 gap-1 relative z-10 shrink-0"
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
          <div
            className="mb-4 flex items-center justify-between gap-2 pb-3.5"
            style={{ borderBottom: '1px solid var(--sidebar-border)' }}
          >
            <h1
              className="inline-flex min-w-0 items-center gap-2.5 text-[15px] font-semibold tracking-[0.02em]"
              style={{ color: 'var(--brand-color)', textShadow: 'var(--brand-shadow)' }}
            >
              <span
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg"
                style={{
                  background: 'var(--accent-glow)',
                  border: '1px solid var(--border-accent)',
                  boxShadow: 'var(--specular-top)',
                }}
              >
                <img
                  src={wordmarkIcon}
                  alt="SkillFlow"
                  className="h-4 w-4 shrink-0 select-none"
                  draggable={false}
                />
              </span>
              <span className="truncate">SkillFlow</span>
            </h1>
            <div className="flex items-center gap-1.5">
              <GlassButton
                size="sm"
                material="clear"
                className="w-8 !px-0 text-[var(--text-muted)]"
                aria-label={t('nav.switchLangTitle')}
                title={t('nav.switchLangTitle')}
                onClick={() => setLang(lang === 'zh' ? 'en' : 'zh')}
                icon={<Languages strokeWidth={1.75} />}
              />
              <GlassMenu>
                <GlassMenuTrigger
                  asChild
                  aria-label={t('nav.selectThemeTitle')}
                  title={t('nav.selectThemeTitle')}
                >
                  <GlassButton
                    size="sm"
                    material="clear"
                    className="w-8 !px-0 text-[var(--text-muted)]"
                    icon={<Palette strokeWidth={1.75} />}
                  />
                </GlassMenuTrigger>
                <GlassMenuContent side="bottom" align="end" className="min-w-44 z-50">
                  {THEMES.map((themeId) => {
                    const swatch = THEME_SWATCHES[themeId]
                    const active = theme === themeId
                    return (
                      <GlassMenuItem
                        key={themeId}
                        onSelect={() => setTheme(themeId)}
                        className="justify-between"
                      >
                        <span className="inline-flex items-center gap-2.5">
                          <span
                            className="inline-flex h-4 w-4 items-center justify-center rounded-md border border-white/20 shadow-xs"
                            style={{ background: swatch.base }}
                          >
                            <span
                              className="h-2 w-2 rounded-full"
                              style={{ background: swatch.accent }}
                            />
                          </span>
                          <span>{THEME_LABELS[themeId]}</span>
                        </span>
                        {active && <Check size={14} style={{ color: 'var(--accent-primary)' }} />}
                      </GlassMenuItem>
                    )
                  })}
                </GlassMenuContent>
              </GlassMenu>
            </div>
          </div>
          <NavItem to="/tools" icon={<Cpu size={16} strokeWidth={1.75} />} label={t('nav.myTools')} end={false} pageKey="tools" />
          <NavItem to="/" icon={<Layers size={16} strokeWidth={1.75} />} label={t('nav.mySkills')} pageKey="dashboard" />
          <NavItem to="/memory" icon={<BrainCircuit size={16} strokeWidth={1.75} />} label={t('nav.myMemory')} pageKey="memory" />
          <NavItem to="/mcp" icon={<PlugZap size={16} strokeWidth={1.75} />} label={t('nav.myMCP')} end={false} pageKey="mcp" />
          <NavItem to="/hooks" icon={<Webhook size={16} strokeWidth={1.75} />} label={t('nav.myHooks')} end={false} pageKey="hooks" />
          <NavItem to="/subagents" icon={<Bot size={16} strokeWidth={1.75} />} label={t('nav.mySubagents')} end={false} pageKey="subagents" />
          <NavItem to="/personas" icon={<UserRoundCog size={16} strokeWidth={1.75} />} label={t('nav.myPersonas')} end={false} pageKey="personas" />
          <NavItem to="/prompts" icon={<TerminalSquare size={16} strokeWidth={1.75} />} label={t('nav.myPrompts')} pageKey="prompts" />
          <NavItem to="/starred" icon={<Star size={16} strokeWidth={1.75} />} label={t('nav.starred')} end={false} pageKey="starred" />
          <div className="flex-1" />
          <div
            className="flex flex-col gap-1 pt-2.5"
            style={{ borderTop: '1px solid var(--sidebar-border)' }}
          >
            <NavItem to="/backup" icon={<Cloud size={16} strokeWidth={1.75} />} label={t('nav.backup')} pageKey="backup" />
            <NavItem to="/settings" icon={<Settings size={16} strokeWidth={1.75} />} label={t('nav.settings')} pageKey="settings" />
            <button
              onClick={() => { void shell.OpenURL(feedbackIssueURL) }}
              className="group flex items-center gap-2.5 px-3 py-2 rounded-[10px] text-sm transition-all duration-150 cursor-pointer"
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
              <MessageSquareWarning size={16} strokeWidth={1.75} className="transition-transform duration-150 group-hover:translate-x-0.5" />
              {t('nav.feedback')}
            </button>
          </div>
        </aside>

        {/* Main content with page transitions */}
        <main className="precision-canvas flex-1 overflow-auto overscroll-none relative">
          <div className="relative z-10 h-full">
            <AnimatedRoutes />
          </div>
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
    <AnimatePresence mode="wait" initial={false}>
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
            <Route path="/personas" element={<Personas />} />
            <Route path="/mcp" element={<MCP />} />
            <Route path="/hooks" element={<Hooks />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </motion.div>
    </AnimatePresence>
  )
}

class AppErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state: { error: Error | null } = { error: null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  render() {
    if (this.state.error) {
      return (
        <div
          className="flex h-screen flex-col items-center justify-center gap-4 p-6 text-center"
          style={{ background: 'var(--app-shell)', color: 'var(--text-primary)' }}
        >
          <AlertTriangle size={28} style={{ color: 'var(--color-error)' }} />
          <p className="text-sm font-medium">{this.state.error.message || 'Unexpected UI error'}</p>
          <GlassButton
            size="sm"
            material="tinted"
            className="bg-[var(--btn-primary-bg)] text-white"
            onClick={() => {
              this.setState({ error: null })
              window.location.replace('/')
            }}
          >
            Reload
          </GlassButton>
        </div>
      )
    }
    return this.props.children
  }
}

export default function App() {
  return (
    <MotionConfig reducedMotion="user">
      <LanguageProvider>
        <ThemeProvider>
          <SkillStatusVisibilityProvider>
            <BrowserRouter>
              <AppErrorBoundary>
                <AppContent />
              </AppErrorBoundary>
            </BrowserRouter>
          </SkillStatusVisibilityProvider>
        </ThemeProvider>
      </LanguageProvider>
    </MotionConfig>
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
        `group relative flex items-center gap-2.5 px-3 py-2 rounded-[10px] text-sm font-medium transition-colors duration-150 ${
          isActive ? 'nav-active' : 'nav-inactive'
        }`
      }
      style={({ isActive }) => ({
        color: isActive ? 'var(--active-text)' : 'var(--text-muted)',
      })}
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
      {({ isActive }) => (
        <>
          {isActive && (
            <motion.span
              layoutId="sidebar-active-pill"
              transition={navPillTransition}
              aria-hidden
              className="pointer-events-none absolute inset-0 rounded-[10px]"
              style={{
                backgroundColor: 'var(--active-surface)',
                border: '1px solid var(--active-border)',
                boxShadow: 'var(--active-shadow), var(--specular-top)',
              }}
            >
              <span
                className="absolute left-0 top-2 bottom-2 w-[3px] rounded-r-full"
                style={{
                  backgroundColor: 'var(--accent-primary)',
                  boxShadow: '0 0 8px var(--accent-primary)',
                }}
              />
            </motion.span>
          )}
          <span
            className="relative z-10 flex shrink-0 transition-transform duration-150 group-hover:translate-x-0.5"
            style={isActive ? { color: 'var(--accent-primary)' } : undefined}
          >
            {icon}
          </span>
          <span className="relative z-10 truncate">{label}</span>
        </>
      )}
    </NavLink>
  )
}

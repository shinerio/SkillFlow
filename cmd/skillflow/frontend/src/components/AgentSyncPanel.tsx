import { ReactNode } from 'react'
import { AnimatePresence, motion } from 'framer-motion'
import { ChevronDown } from 'lucide-react'
import { useLanguage } from '../contexts/LanguageContext'

interface AgentSyncPanelProps {
  title: string
  hint?: string
  summary?: string
  expanded: boolean
  onToggle: () => void
  headerActions?: ReactNode
  children: ReactNode
}

export function AgentSyncPanel({
  title,
  hint,
  summary,
  expanded,
  onToggle,
  headerActions,
  children,
}: AgentSyncPanelProps) {
  const { t } = useLanguage()
  const toggleLabel = expanded ? t('common.collapse') : t('common.expand')

  return (
    <div
      className="rounded-2xl p-4"
      style={{
        background: 'var(--bg-surface)',
        border: '1px solid var(--border-base)',
        boxShadow: 'var(--shadow-card)',
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={expanded}
          className="flex flex-1 min-w-0 items-start justify-between gap-3 text-left cursor-pointer"
        >
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <p className="text-sm font-semibold" style={{ color: 'var(--text-primary)' }}>
                {title}
              </p>
              {summary && (
                <span
                  className="text-[11px] px-2 py-0.5 rounded-full font-medium"
                  style={{
                    background: 'var(--bg-hover)',
                    color: 'var(--text-muted)',
                  }}
                >
                  {summary}
                </span>
              )}
            </div>
            {expanded && hint && (
              <p className="text-xs mt-1" style={{ color: 'var(--text-muted)' }}>
                {hint}
              </p>
            )}
          </div>
        </button>

        <div className="flex items-center gap-2 shrink-0">
          {headerActions}
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={expanded}
            aria-label={toggleLabel}
            title={toggleLabel}
            className="flex items-center gap-1 rounded-lg px-2 py-1 text-xs transition-colors cursor-pointer"
            style={{
              background: 'var(--bg-hover)',
              color: 'var(--text-muted)',
            }}
          >
            <span>{toggleLabel}</span>
            <ChevronDown
              size={14}
              className="transition-transform duration-200"
              style={{ transform: expanded ? 'rotate(180deg)' : 'rotate(0deg)' }}
            />
          </button>
        </div>
      </div>

      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div
            key="agent-sync-panel-body"
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
            className="overflow-hidden"
          >
            <div className="pt-3">
              {children}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

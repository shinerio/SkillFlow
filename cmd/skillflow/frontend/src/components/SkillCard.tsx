import { useRef, useState } from 'react'
import { Github, FolderOpen, FolderOpenDot, Settings2, Trash2 } from 'lucide-react'
import ContextMenu from './ContextMenu'
import { shell } from '../lib/shell'
import { useLanguage } from '../contexts/LanguageContext'
import { ToolIcon } from '../config/toolIcons'
import { summarizeInstalledAgents } from '../lib/skillInstall'
import { formatTargetLabel, isRemoteTargetKey } from '../lib/remoteHosts'

interface Skill {
  id: string
  name: string
  category: string
  source: 'github' | 'manual'
  path?: string
  // Managed install records — the source of truth for the installed state
  // (issue #104), never the presence index.
  installedAgents?: string[]
}
interface Props {
  skill: Skill
  showInstalledAgents: boolean
  categories: string[]
  onOpen: () => void
  onManage: () => void
  onDelete: () => void
  onMoveCategory: (category: string) => void
  dragging?: boolean
  dropTargetActive?: boolean
  onDragStateChange?: (dragging: boolean) => void
  selectMode?: boolean
  selected?: boolean
  onToggleSelect?: () => void
  onHoverStart?: (rect: DOMRect) => void
  onHoverEnd?: () => void
}

export default function SkillCard({
  skill, showInstalledAgents, categories, onOpen, onManage, onDelete, onMoveCategory,
  dragging = false, dropTargetActive = false, onDragStateChange,
  selectMode, selected, onToggleSelect,
  onHoverStart, onHoverEnd,
}: Props) {
  const { t } = useLanguage()
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const cardRef = useRef<HTMLDivElement>(null)
  const dragGhostRef = useRef<HTMLDivElement | null>(null)

  const installedAgents = showInstalledAgents ? (skill.installedAgents ?? []) : []
  const { visibleAgents, overflowCount, installed } = summarizeInstalledAgents(installedAgents)
  const sourceLabel = skill.source === 'github' ? t('common.sourceGitHub') : t('common.sourceManual')

  const setCardDragImage = (e: React.DragEvent) => {
    if (!cardRef.current) return
    const clone = cardRef.current.cloneNode(true) as HTMLDivElement
    const rect = cardRef.current.getBoundingClientRect()
    clone.style.width = `${Math.max(rect.width * 0.82, 180)}px`
    clone.style.transform = 'scale(0.82)'
    clone.style.transformOrigin = 'top left'
    clone.style.opacity = '0.96'
    clone.style.pointerEvents = 'none'
    clone.style.position = 'fixed'
    clone.style.top = '-1000px'
    clone.style.left = '-1000px'
    clone.style.zIndex = '9999'
    document.body.appendChild(clone)
    dragGhostRef.current = clone
    e.dataTransfer.setDragImage(clone, 24, 18)
  }

  const cleanupDragGhost = () => {
    if (dragGhostRef.current?.parentNode) {
      dragGhostRef.current.parentNode.removeChild(dragGhostRef.current)
    }
    dragGhostRef.current = null
  }

  const handleContextMenu = (e: React.MouseEvent) => {
    if (selectMode) return
    e.preventDefault()
    setMenu({ x: e.clientX, y: e.clientY })
  }

  const handleClick = () => {
    if (selectMode) onToggleSelect?.()
    else onOpen()
  }

  const handleMouseEnter = () => {
    if (selectMode) return
    if (cardRef.current) onHoverStart?.(cardRef.current.getBoundingClientRect())
  }

  const handleMouseLeave = () => {
    onHoverEnd?.()
  }

  const handleOpenFolder = (e: React.MouseEvent) => {
    e.stopPropagation()
    if (skill.path) shell.OpenPath(skill.path)
  }

  const stopActionPointer = (event: React.PointerEvent<HTMLButtonElement>) => {
    event.stopPropagation()
  }

  const menuItems = [
    ...categories.filter(c => c !== skill.category).map(c => ({
      label: t('skillCard.moveTo', { cat: c }),
      onClick: () => onMoveCategory(c),
    })),
    { label: t('skillCard.delete'), onClick: onDelete, danger: true },
  ]

  if (dragging && dropTargetActive) {
    return (
      <div className="relative min-h-[88px] rounded-xl border border-transparent bg-transparent">
        <div className="absolute inset-x-4 top-1/2 -translate-y-1/2 h-[2px] rounded-full"
          style={{ background: 'var(--accent-primary)', boxShadow: 'var(--glow-accent-sm)' }} />
      </div>
    )
  }

  return (
    <>
      <div
        ref={cardRef}
        data-skill-card-id={skill.id}
        draggable={!selectMode}
        onDragStart={e => {
          if (selectMode) return
          e.dataTransfer.setData('text/plain', skill.id)
          e.dataTransfer.setData('application/x-skillflow-skill-id', skill.id)
          e.dataTransfer.effectAllowed = 'move'
          setCardDragImage(e)
          onDragStateChange?.(true)
        }}
        onDragEnd={() => {
          cleanupDragGhost()
          onDragStateChange?.(false)
        }}
        onContextMenu={handleContextMenu}
        onClick={handleClick}
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
        className={`card-base relative flex min-h-[118px] flex-col p-4 group ${selectMode ? 'cursor-pointer' : 'cursor-grab'} ${
          dragging ? 'opacity-55 scale-[0.96]' : ''
        }`}
        style={selected ? {
          background: 'var(--accent-glow)',
          borderColor: 'var(--border-accent)',
          boxShadow: 'var(--glow-accent-sm)',
        } : undefined}
      >
        {selectMode && (
          <div className="absolute top-2 left-2 z-10">
            <div
              className="w-4 h-4 rounded border-2 flex items-center justify-center transition-all duration-150"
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
          </div>
        )}

        {!selectMode && skill.path && (
          <button
            onClick={handleOpenFolder}
            title={t('skillCard.openDir')}
            className="absolute top-2 right-2 z-10 p-1 rounded opacity-0 group-hover:opacity-100 transition-all"
            style={{ color: 'var(--text-muted)' }}
            onMouseEnter={e => { e.currentTarget.style.background = 'var(--bg-overlay)'; e.currentTarget.style.color = 'var(--text-primary)' }}
            onMouseLeave={e => { e.currentTarget.style.background = ''; e.currentTarget.style.color = 'var(--text-muted)' }}
          >
            <FolderOpenDot size={14} />
          </button>
        )}

        <div className={`min-w-0 ${selectMode ? 'pl-5' : 'pr-5'}`}>
          <p
            className="min-h-[2.75rem] font-medium text-sm leading-snug line-clamp-2"
            style={{ color: 'var(--text-primary)' }}
          >
            {skill.name}
          </p>
        </div>

        <div className="mt-auto flex min-w-0 items-center gap-2 pt-3 border-t" style={{ borderColor: 'var(--sidebar-border)' }}>
          <span
            className="inline-flex max-w-[104px] shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-medium"
            style={skill.source === 'github' ? {
              color: 'var(--accent-primary)',
              background: 'var(--accent-glow)',
              border: '1px solid var(--border-accent)',
            } : {
              color: 'var(--text-muted)',
              background: 'var(--bg-base)',
              border: '1px solid var(--border-base)',
            }}
          >
            {skill.source === 'github'
              ? <Github size={11} className="shrink-0" />
              : <FolderOpen size={11} className="shrink-0" />}
            <span className="truncate">{sourceLabel}</span>
          </span>
          <div className="flex items-center gap-1 min-w-0">
            {visibleAgents.map((agentName) => {
              const remote = isRemoteTargetKey(agentName)
              return (
                <span key={agentName} title={formatTargetLabel(agentName)} className="relative inline-flex shrink-0">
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
            {overflowCount > 0 && (
              <span className="shrink-0 font-mono text-[10px] font-semibold" style={{ color: 'var(--text-muted)' }}>
                +{overflowCount}
              </span>
            )}
            {!installed && (
              <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>{t('common.notInstalled')}</span>
            )}
          </div>
          {!selectMode && (
            <>
              <button
                type="button"
                onPointerDown={stopActionPointer}
                onClick={(event) => {
                  event.stopPropagation()
                  onManage()
                }}
                title={t('common.manageInstall')}
                className="ml-auto shrink-0 rounded-md p-1 opacity-0 transition-all duration-150 group-hover:opacity-100 hover:bg-[var(--bg-hover)] cursor-pointer"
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
                className="shrink-0 rounded-md p-1 opacity-0 transition-all duration-150 group-hover:opacity-100 hover:bg-[var(--bg-hover)] cursor-pointer"
                style={{ color: 'var(--color-error)' }}
              >
                <Trash2 size={12} />
              </button>
            </>
          )}
          {installed && (
            <span className="shrink-0 w-1.5 h-1.5 rounded-full" style={{ background: 'var(--color-success)', boxShadow: '0 0 6px var(--color-success)' }} title={t('common.installedToAgents')} />
          )}
        </div>
      </div>
      {menu && (
        <ContextMenu x={menu.x} y={menu.y} items={menuItems} onClose={() => setMenu(null)} />
      )}
    </>
  )
}

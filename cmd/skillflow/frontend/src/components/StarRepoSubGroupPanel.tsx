import { useState } from 'react'
import { AlertCircle, Folder, FolderOpen, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import ContextMenu from './ContextMenu'
import {
  CreateStarRepoSubGroup,
  DeleteStarRepoSubGroup,
  RenameStarRepoSubGroup,
} from '../lib/backend'
import { UNCATEGORIZED_SUBGROUP } from '../lib/starredRepoListState'
import { useLanguage } from '../contexts/LanguageContext'
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogIcon,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog'
import {
  GlassMenu,
  GlassMenuContent,
  GlassMenuItem,
  GlassMenuTrigger,
} from '@/components/liquid-glass/glass-menu'
import { toast } from '@/components/liquid-glass/glass-toast'

interface Props {
  groupID: string
  subGroups: string[]
  counts: {
    total: number
    uncategorized: number
    bySubGroup: Record<string, number>
  }
  selected: string | null
  draggingRepoURL: string | null
  onSelect: (subGroup: string | null) => void
  onDropRepo: (repoURL: string, targetSubGroup: string) => void
  onRefresh: () => Promise<void> | void
}

export default function StarRepoSubGroupPanel({
  groupID,
  subGroups,
  counts,
  selected,
  draggingRepoURL,
  onSelect,
  onDropRepo,
  onRefresh,
}: Props) {
  const { t } = useLanguage()
  const [menu, setMenu] = useState<{ x: number; y: number; subGroup: string } | null>(null)
  const [renaming, setRenaming] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [creating, setCreating] = useState(false)
  const [createValue, setCreateValue] = useState('')
  const [dragTarget, setDragTarget] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<{ name: string; count: number } | null>(null)
  const [deleting, setDeleting] = useState(false)

  const acceptsDrop = draggingRepoURL !== null

  const getRowStyle = (isActive: boolean, isDragTarget: boolean) => {
    if (isActive || isDragTarget) {
      return {
        background: 'var(--active-surface)',
        color: 'var(--active-text)',
        border: '1px solid var(--active-border)',
        boxShadow: 'var(--active-shadow)',
      }
    }
    return {
      color: 'var(--text-muted)',
      border: '1px solid transparent',
    }
  }

  const handleDragOver = (e: React.DragEvent, targetKey: string) => {
    if (!acceptsDrop) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    setDragTarget(targetKey)
  }

  const handleDragLeave = (targetKey: string) => {
    if (dragTarget === targetKey) {
      setDragTarget(null)
    }
  }

  const handleDrop = (e: React.DragEvent, targetSubGroup: string) => {
    e.preventDefault()
    setDragTarget(null)
    const repoURL =
      e.dataTransfer.getData('application/x-skillflow-star-repo-url') ||
      e.dataTransfer.getData('text/plain') ||
      draggingRepoURL ||
      ''
    if (repoURL) {
      onDropRepo(repoURL, targetSubGroup)
    }
  }

  const submitCreate = async () => {
    const trimmed = createValue.trim()
    setCreating(false)
    setCreateValue('')
    if (!trimmed) return
    try {
      await CreateStarRepoSubGroup(groupID, trimmed)
      await onRefresh()
      onSelect(trimmed)
    } catch (e: any) {
      toast.error(t('starred.subGroupOpFailed', { error: String(e?.message ?? e) }))
    }
  }

  const submitRename = async (oldName: string) => {
    const trimmed = renameValue.trim()
    setRenaming(null)
    setRenameValue('')
    if (!trimmed || trimmed === oldName) return
    try {
      await RenameStarRepoSubGroup(groupID, oldName, trimmed)
      if (selected && selected.toLowerCase() === oldName.toLowerCase()) {
        onSelect(trimmed)
      }
      await onRefresh()
    } catch (e: any) {
      toast.error(t('starred.subGroupOpFailed', { error: String(e?.message ?? e) }))
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await DeleteStarRepoSubGroup(groupID, deleteTarget.name)
      if (selected && selected.toLowerCase() === deleteTarget.name.toLowerCase()) {
        onSelect(null)
      }
      setDeleteTarget(null)
      await onRefresh()
    } catch (e: any) {
      toast.error(t('starred.subGroupOpFailed', { error: String(e?.message ?? e) }))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div
      className="w-52 flex-shrink-0 p-3 flex flex-col gap-0.5 overflow-y-auto"
      style={{ borderRight: '1px solid var(--border-base)' }}
    >
      <div
        onClick={() => onSelect(null)}
        onDragEnter={e => handleDragOver(e, '__all__')}
        onDragOver={e => handleDragOver(e, '__all__')}
        onDragLeave={() => handleDragLeave('__all__')}
        onDrop={e => handleDrop(e, '')}
        className="flex items-center justify-between gap-2 px-3 py-2 rounded-lg text-sm cursor-pointer transition-all duration-150"
        style={getRowStyle(selected === null, dragTarget === '__all__')}
        onMouseEnter={e => {
          if (selected !== null && dragTarget !== '__all__') {
            e.currentTarget.style.backgroundColor = 'var(--bg-hover)'
            e.currentTarget.style.color = 'var(--text-primary)'
          }
        }}
        onMouseLeave={e => {
          if (selected !== null && dragTarget !== '__all__') {
            e.currentTarget.style.backgroundColor = ''
            e.currentTarget.style.color = 'var(--text-muted)'
          }
        }}
      >
        <span className="truncate">{t('starred.subGroupAll')}</span>
        <span className="text-[11px] opacity-60 shrink-0">{counts.total}</span>
      </div>

      {subGroups.length > 0 && (
        <div
          onClick={() => onSelect(UNCATEGORIZED_SUBGROUP)}
          onDragEnter={e => handleDragOver(e, UNCATEGORIZED_SUBGROUP)}
          onDragOver={e => handleDragOver(e, UNCATEGORIZED_SUBGROUP)}
          onDragLeave={() => handleDragLeave(UNCATEGORIZED_SUBGROUP)}
          onDrop={e => handleDrop(e, '')}
          className="flex items-center justify-between gap-2 px-3 py-2 rounded-lg text-sm cursor-pointer transition-all duration-150"
          style={getRowStyle(selected === UNCATEGORIZED_SUBGROUP, dragTarget === UNCATEGORIZED_SUBGROUP)}
          onMouseEnter={e => {
            if (selected !== UNCATEGORIZED_SUBGROUP && dragTarget !== UNCATEGORIZED_SUBGROUP) {
              e.currentTarget.style.backgroundColor = 'var(--bg-hover)'
              e.currentTarget.style.color = 'var(--text-primary)'
            }
          }}
          onMouseLeave={e => {
            if (selected !== UNCATEGORIZED_SUBGROUP && dragTarget !== UNCATEGORIZED_SUBGROUP) {
              e.currentTarget.style.backgroundColor = ''
              e.currentTarget.style.color = 'var(--text-muted)'
            }
          }}
        >
          <span className="truncate">{t('starred.subGroupUncategorized')}</span>
          <span className="text-[11px] opacity-60 shrink-0">{counts.uncategorized}</span>
        </div>
      )}

      {subGroups.map(sub => {
        const isSelected = selected !== null && selected !== UNCATEGORIZED_SUBGROUP && selected.toLowerCase() === sub.toLowerCase()
        const count = counts.bySubGroup[sub.toLowerCase()] ?? 0

        if (renaming === sub) {
          return (
            <input
              key={sub}
              autoFocus
              value={renameValue}
              onChange={e => setRenameValue(e.target.value)}
              onBlur={() => { void submitRename(sub) }}
              onKeyDown={e => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  void submitRename(sub)
                }
                if (e.key === 'Escape') {
                  setRenaming(null)
                  setRenameValue('')
                }
              }}
              className="input-base px-3 py-1.5 rounded-lg text-sm w-full"
            />
          )
        }

        return (
          <div
            key={sub}
            onClick={() => onSelect(sub)}
            onDragEnter={e => handleDragOver(e, sub)}
            onDragOver={e => handleDragOver(e, sub)}
            onDragLeave={() => handleDragLeave(sub)}
            onDrop={e => handleDrop(e, sub)}
            onContextMenu={e => {
              e.preventDefault()
              setMenu({ x: e.clientX, y: e.clientY, subGroup: sub })
            }}
            className="group flex items-center justify-between gap-1.5 px-3 py-2 rounded-lg text-sm cursor-pointer transition-all duration-150"
            style={getRowStyle(isSelected, dragTarget === sub)}
            onMouseEnter={e => {
              if (!isSelected && dragTarget !== sub) {
                e.currentTarget.style.backgroundColor = 'var(--bg-hover)'
                e.currentTarget.style.color = 'var(--text-primary)'
              }
            }}
            onMouseLeave={e => {
              if (!isSelected && dragTarget !== sub) {
                e.currentTarget.style.backgroundColor = ''
                e.currentTarget.style.color = 'var(--text-muted)'
              }
            }}
          >
            <span className="flex items-center gap-2 min-w-0 flex-1">
              {isSelected ? <FolderOpen size={13} className="shrink-0" /> : <Folder size={13} className="shrink-0 opacity-70" />}
              <span className="truncate" title={sub}>{sub}</span>
            </span>
            <span className="flex items-center gap-1 shrink-0" onClick={e => e.stopPropagation()}>
              <span className="text-[11px] opacity-60 group-hover:hidden">{count}</span>
              <GlassMenu>
                <GlassMenuTrigger asChild>
                  <button
                    type="button"
                    aria-label={sub}
                    className="hidden group-hover:inline-flex items-center justify-center p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10"
                  >
                    <MoreHorizontal size={13} />
                  </button>
                </GlassMenuTrigger>
                <GlassMenuContent side="right" align="start" className="min-w-32 z-50">
                  <GlassMenuItem
                    onSelect={() => {
                      setRenaming(sub)
                      setRenameValue(sub)
                    }}
                  >
                    <Pencil size={12} /> {t('starred.renameSubGroup')}
                  </GlassMenuItem>
                  <GlassMenuItem
                    onSelect={() => setDeleteTarget({ name: sub, count })}
                    className="text-[var(--color-error)]"
                  >
                    <Trash2 size={12} /> {t('starred.deleteSubGroup')}
                  </GlassMenuItem>
                </GlassMenuContent>
              </GlassMenu>
            </span>
          </div>
        )
      })}

      {creating ? (
        <input
          autoFocus
          value={createValue}
          placeholder={t('starred.subGroupPlaceholder')}
          onChange={e => setCreateValue(e.target.value)}
          onBlur={() => { void submitCreate() }}
          onKeyDown={e => {
            if (e.key === 'Enter') {
              e.preventDefault()
              void submitCreate()
            }
            if (e.key === 'Escape') {
              setCreating(false)
              setCreateValue('')
            }
          }}
          className="input-base px-3 py-1.5 rounded-lg text-sm w-full mt-1"
        />
      ) : (
        <button
          type="button"
          onClick={() => setCreating(true)}
          aria-label={t('starred.newSubGroup')}
          title={t('starred.newSubGroup')}
          className="flex items-center justify-center h-8 w-full mt-1 rounded-lg transition-colors cursor-pointer"
          style={{ color: 'var(--text-muted)', border: '1px dashed var(--border-base)' }}
          onMouseEnter={e => {
            e.currentTarget.style.color = 'var(--text-primary)'
            e.currentTarget.style.backgroundColor = 'var(--bg-hover)'
          }}
          onMouseLeave={e => {
            e.currentTarget.style.color = 'var(--text-muted)'
            e.currentTarget.style.backgroundColor = ''
          }}
        >
          <Plus size={14} />
        </button>
      )}

      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          items={[
            {
              label: t('starred.renameSubGroup'),
              onClick: () => {
                setRenaming(menu.subGroup)
                setRenameValue(menu.subGroup)
              },
            },
            {
              label: t('starred.deleteSubGroup'),
              onClick: () => {
                const count = counts.bySubGroup[menu.subGroup.toLowerCase()] ?? 0
                setDeleteTarget({ name: menu.subGroup, count })
              },
              danger: true,
            },
          ]}
          onClose={() => setMenu(null)}
        />
      )}

      <GlassDialog open={deleteTarget !== null} onOpenChange={open => { if (!open && !deleting) setDeleteTarget(null) }}>
        <GlassDialogContent className="w-[min(420px,calc(100%-2rem))]">
          <GlassDialogIcon>
            <AlertCircle style={{ color: 'var(--color-warning)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>{t('starred.deleteSubGroupTitle')}</GlassDialogTitle>
          <GlassDialogDescription>
            {deleteTarget && deleteTarget.count > 0
              ? t('starred.deleteSubGroupWithReposDesc', { name: deleteTarget.name, count: deleteTarget.count })
              : t('starred.deleteSubGroupDesc', { name: deleteTarget?.name ?? '' })}
          </GlassDialogDescription>
          <GlassDialogFooter>
            <GlassDialogClose disabled={deleting}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose
              variant="solid"
              disabled={deleting}
              onClick={() => { void confirmDelete() }}
            >
              {t('common.delete')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </div>
  )
}

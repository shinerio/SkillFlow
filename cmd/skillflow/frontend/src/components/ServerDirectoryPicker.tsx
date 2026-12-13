import { useEffect, useState } from 'react'
import { Folder, FolderOpen, ArrowUp } from 'lucide-react'
import { GlassButton } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogFooter, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { listServerDirectory, onDirectoryRequest, type DirectoryRequest } from '../lib/shell'
import { useLanguage } from '../contexts/LanguageContext'

type Entry = { name: string; path: string; isDir: boolean }

/** Web-only directory chooser. It is mounted once at the app root and answers
 * shell.OpenFolderDialog requests with a server-side path. */
export default function ServerDirectoryPicker() {
  const { t } = useLanguage()
  const [request, setRequest] = useState<DirectoryRequest | null>(null)
  const [path, setPath] = useState('')
  const [entries, setEntries] = useState<Entry[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => onDirectoryRequest((next) => {
    setRequest(next)
    setPath(next.defaultDir || '')
  }), [])

  useEffect(() => {
    if (!request) return
    let active = true
    setLoading(true)
    listServerDirectory(path).then((items) => {
      if (active) setEntries(items ?? [])
    }).catch(() => {
      if (active) setEntries([])
    }).finally(() => {
      if (active) setLoading(false)
    })
    return () => { active = false }
  }, [path, request])

  const close = (value: string) => {
    request?.resolve(value)
    setRequest(null)
  }
  const parent = path.replace(/\/+$/, '').split('/').slice(0, -1).join('/') || '/'

  return (
    <GlassDialog open={request !== null} onOpenChange={open => { if (!open) close('') }}>
      <GlassDialogContent className="w-[min(38.75rem,calc(100%-2rem))]">
        <GlassDialogTitle>{t('web.directoryPicker.title')}</GlassDialogTitle>
        <div className="flex items-center gap-2">
          <GlassInput
            size="md"
            value={path}
            onValueChange={value => setPath(value)}
            onKeyDown={(event) => { if (event.key === 'Enter') setPath(path) }}
            className="min-w-0 flex-1 w-auto"
            placeholder="/home/user/skills"
            clearLabel={t('common.clear')}
            clearable={false}
          />
          <GlassButton
            size="md"
            className="w-10 !px-0"
            aria-label={t('web.directoryPicker.parent')}
            onClick={() => setPath(parent)}
            icon={<ArrowUp />}
          />
        </div>
        <div className="min-h-0 rounded-xl overflow-auto max-h-64" style={{ background: 'var(--bg-surface)', border: '1px solid var(--border-base)' }}>
          {loading && <div className="p-4 text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>}
          {!loading && entries.length === 0 && <div className="p-4 text-sm" style={{ color: 'var(--text-muted)' }}>{t('web.directoryPicker.empty')}</div>}
          {entries.map((entry) => (
            <button
              key={entry.path}
              onClick={() => setPath(entry.path)}
              className="w-full flex items-center gap-2.5 px-3 py-2 text-left text-sm transition-colors duration-150 hover:bg-[var(--bg-hover)] cursor-pointer"
            >
              {entry.isDir
                ? <Folder size={15} strokeWidth={1.75} style={{ color: 'var(--accent-primary)' }} />
                : <FolderOpen size={15} strokeWidth={1.75} style={{ color: 'var(--text-muted)' }} />}
              <span className="truncate font-mono text-xs">{entry.name}</span>
            </button>
          ))}
        </div>
        <p className="text-xs opacity-60">{t('web.directoryPicker.hint')}</p>
        <GlassDialogFooter>
          <GlassDialogClose onClick={() => close('')}>{t('common.cancel')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={() => close(path)}>{t('web.directoryPicker.select')}</GlassDialogClose>
        </GlassDialogFooter>
      </GlassDialogContent>
    </GlassDialog>
  )
}
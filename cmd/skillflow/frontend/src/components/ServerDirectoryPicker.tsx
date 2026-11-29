import { useEffect, useState } from 'react'
import { Folder, FolderOpen, ArrowUp, Check, X } from 'lucide-react'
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

  if (!request) return null

  const close = (value: string) => {
    request.resolve(value)
    setRequest(null)
  }
  const parent = path.replace(/\/+$/, '').split('/').slice(0, -1).join('/') || '/'

  return (
    <div className="fixed inset-0 z-[10000] flex items-center justify-center" style={{ background: 'rgba(0,0,0,.45)' }}>
      <div className="w-[min(620px,92vw)] rounded-xl p-5 shadow-2xl" style={{ background: 'var(--bg-elevated)', color: 'var(--text-primary)' }}>
        <div className="flex items-center justify-between mb-4">
          <h3 className="text-base font-semibold">{t('web.directoryPicker.title')}</h3>
          <button onClick={() => close('')} className="p-1 rounded hover:opacity-70" aria-label="close"><X size={18} /></button>
        </div>
        <div className="flex gap-2 mb-3">
          <input
            value={path}
            onChange={(event) => setPath(event.target.value)}
            onKeyDown={(event) => { if (event.key === 'Enter') setPath(path) }}
            className="flex-1 rounded-lg px-3 py-2 text-sm outline-none"
            style={{ background: 'var(--bg-surface)', border: '1px solid var(--border)' }}
            placeholder="/home/user/skills"
          />
          <button onClick={() => setPath(parent)} className="px-3 py-2 rounded-lg text-sm" style={{ background: 'var(--bg-surface)' }}>
            <ArrowUp size={16} />
          </button>
        </div>
        <div className="rounded-lg overflow-auto max-h-64" style={{ background: 'var(--bg-surface)', border: '1px solid var(--border)' }}>
          {loading && <div className="p-4 text-sm" style={{ color: 'var(--text-muted)' }}>{t('common.loading')}</div>}
          {!loading && entries.length === 0 && <div className="p-4 text-sm" style={{ color: 'var(--text-muted)' }}>{t('web.directoryPicker.empty')}</div>}
          {entries.map((entry) => (
            <button
              key={entry.path}
              onClick={() => setPath(entry.path)}
              className="w-full flex items-center gap-2 px-3 py-2 text-left text-sm hover:opacity-80"
            >
              {entry.isDir ? <Folder size={15} /> : <FolderOpen size={15} />}
              <span className="truncate">{entry.name}</span>
            </button>
          ))}
        </div>
        <p className="text-xs mt-3" style={{ color: 'var(--text-muted)' }}>{t('web.directoryPicker.hint')}</p>
        <div className="flex justify-end gap-2 mt-4">
          <button onClick={() => close('')} className="px-4 py-2 rounded-lg text-sm" style={{ background: 'var(--bg-surface)' }}>{t('common.cancel')}</button>
          <button onClick={() => close(path)} className="px-4 py-2 rounded-lg text-sm flex items-center gap-1" style={{ background: 'var(--accent)', color: '#fff' }}>
            <Check size={15} /> {t('web.directoryPicker.select')}
          </button>
        </div>
      </div>
    </div>
  )
}

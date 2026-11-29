import { isWeb } from './platform'

export type UploadProgress = (loaded: number, total: number) => void
export type UploadResult = { uploadID: string; dir: string }

export function isDirectoryUploadSupported(): boolean {
  return typeof document !== 'undefined' && 'webkitdirectory' in document.createElement('input')
}

/**
 * Opens a temporary file input. `directory` uses the non-standard but widely
 * supported webkitdirectory attribute; `file` is the plain file picker.
 */
export function pickFiles(options: { directory?: boolean; accept?: string; multiple?: boolean }): Promise<File[]> {
  return new Promise((resolve) => {
    const input = document.createElement('input')
    input.type = 'file'
    input.style.display = 'none'
    if (options.directory) (input as any).webkitdirectory = true
    if (options.accept) input.accept = options.accept
    input.multiple = options.multiple ?? true
    input.addEventListener('change', () => {
      resolve(Array.from(input.files ?? []))
      input.remove()
    }, { once: true })
    document.body.appendChild(input)
    input.click()
  })
}

export function uploadFiles(kind: 'directory' | 'zip', files: File[], onProgress?: UploadProgress): Promise<UploadResult> {
  if (!isWeb) return Promise.reject(new Error('upload is only available in the web build'))
  if (!files.length) return Promise.resolve({ uploadID: '', dir: '' })

  const form = new FormData()
  form.append('kind', kind)
  for (const file of files) {
    const relative = kind === 'zip' ? (file.name || 'archive.zip') : ((file as any).webkitRelativePath || file.name)
    form.append(relative, file, file.name)
  }

  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/upload')
    xhr.withCredentials = true
    xhr.upload.onprogress = (event) => onProgress?.(event.loaded, event.total)
    xhr.onerror = () => reject(new Error('upload failed'))
    xhr.onload = () => {
      let payload: any = null
      try { payload = JSON.parse(xhr.responseText) } catch { /* handled below */ }
      if (xhr.status < 200 || xhr.status >= 300 || !payload?.ok) {
        reject(new Error(payload?.error || `upload status ${xhr.status}`))
        return
      }
      resolve(payload.result as UploadResult)
    }
    xhr.send(form)
  })
}

/** Recursively flattens dropped directory entries into browser File objects. */
export async function filesFromDataTransfer(data: DataTransfer): Promise<File[]> {
  const files: File[] = []
  const items = Array.from(data.items ?? []).filter((item) => item.kind === 'file')
  const entries = items.map((item) => (item as any).webkitGetAsEntry?.()).filter(Boolean)

  const readEntry = (entry: any, prefix: string): Promise<void> => {
    if (!entry) return Promise.resolve()
    if (entry.isFile) {
      return new Promise((resolve) => {
        entry.file((file: File) => {
          Object.defineProperty(file, 'webkitRelativePath', { value: prefix + file.name })
          files.push(file)
          resolve()
        }, () => resolve())
      })
    }
    if (entry.isDirectory) {
      return new Promise((resolve) => {
        const reader = (entry as any).createReader()
        const children: any[] = []
        const next = () => {
          reader.readEntries(async (batch: any[]) => {
            if (!batch.length) {
              for (const child of children) await readEntry(child, prefix + child.name + '/')
              resolve()
              return
            }
            children.push(...batch)
            next()
          }, () => resolve())
        }
        next()
      })
    }
    return Promise.resolve()
  }

  if (entries.length) {
    for (const entry of entries) await readEntry(entry, '')
    return files
  }
  return Array.from(data.files ?? [])
}

import { isWeb } from './platform'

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

export function uploadFiles(
  kind: 'directory' | 'zip',
  files: File[],
  onProgress?: (loaded: number, total: number) => void,
): Promise<{ uploadID: string; dir: string }> {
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
      resolve(payload.result as { uploadID: string; dir: string })
    }
    xhr.send(form)
  })
}

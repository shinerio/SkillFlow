/**
 * Platform boundary for shell-only capabilities.
 *
 * Desktop builds forward verbatim to the generated Wails bindings. The
 * headless server build implements the same signatures in the browser, using
 * /invoke for server facts, /api/upload for local files, and visible notices
 * for operations that only make sense on the operator's own desktop.
 */
import * as wailsApp from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { backendClient } from './backendClient'
import { isWeb } from './platform'
import { createWebEventRegister, type WailsEventRegister } from './wailsEvents'
import { pickFiles, uploadFiles } from './upload'

export { isWeb }

function toast(message: string) {
  if (typeof document === 'undefined') return
  let host = document.getElementById('skillflow-toast-host')
  if (!host) {
    host = document.createElement('div')
    host.id = 'skillflow-toast-host'
    host.style.cssText = 'position:fixed;bottom:24px;right:24px;z-index:99999;display:flex;flex-direction:column;gap:8px'
    document.body.appendChild(host)
  }
  const item = document.createElement('div')
  item.textContent = message
  item.style.cssText = 'padding:10px 14px;border-radius:8px;background:#1f2937;color:#fff;font-size:13px;box-shadow:0 6px 20px rgba(0,0,0,.25);max-width:360px'
  host.appendChild(item)
  window.setTimeout(() => item.remove(), 5000)
}

async function copyServerPath(path: string) {
  let copied = false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(path)
      copied = true
    }
  } catch { /* fall through to execCommand */ }
  if (!copied && typeof document !== 'undefined') {
    const area = document.createElement('textarea')
    area.value = path
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    try { copied = document.execCommand('copy') } catch { copied = false }
    area.remove()
  }
  toast(copied ? `已复制服务器路径：${path}` : `服务器路径：${path}`)
}

const DIRECTORY_REQUEST_EVENT = 'skillflow:directory-request'
export type DirectoryRequest = { defaultDir: string; resolve: (path: string) => void }

/** Called by ServerDirectoryPicker to take ownership of a pending request. */
export function onDirectoryRequest(handler: (request: DirectoryRequest) => void): () => void {
  const listener = (event: Event) => handler((event as CustomEvent<DirectoryRequest>).detail)
  window.addEventListener(DIRECTORY_REQUEST_EVENT, listener)
  return () => window.removeEventListener(DIRECTORY_REQUEST_EVENT, listener)
}

function requestDirectory(defaultDir: string): Promise<string> {
  return new Promise((resolve) => {
    window.dispatchEvent(new CustomEvent<DirectoryRequest>(DIRECTORY_REQUEST_EVENT, {
      detail: { defaultDir, resolve },
    }))
  })
}

export const wailsShell = {
  OpenURL: (url: string) => wailsApp.OpenURL(url),
  OpenPath: (path: string) => wailsApp.OpenPath(path),
  OpenLogDir: () => wailsApp.OpenLogDir(),
  OpenAppDataDir: () => wailsApp.OpenAppDataDir(),
  OpenGitBackupDir: () => wailsApp.OpenGitBackupDir(),
  OpenMemoryInEditor: (type: string, name: string) => wailsApp.OpenMemoryInEditor(type, name),
  GetAppVersion: () => wailsApp.GetAppVersion(),
  GetAppDataDir: () => wailsApp.GetAppDataDir(),
  GetLogDir: () => wailsApp.GetLogDir(),
  OpenFolderDialog: (defaultDir: string) => wailsApp.OpenFolderDialog(defaultDir),
  DownloadAppUpdate: (url: string) => wailsApp.DownloadAppUpdate(url),
  ApplyAppUpdate: () => wailsApp.ApplyAppUpdate(),
  PrepareImportPrompts: () => wailsApp.PrepareImportPrompts(),
  ExportPromptsByNames: (names: string[]) => wailsApp.ExportPromptsByNames(names),
  ListServerDirectory: async (_dir: string): Promise<any[]> => [],
  UploadDirectory: async (): Promise<{ uploadID: string; dir: string }> => ({ uploadID: '', dir: '' }),
  CleanupUploadDir: async (_uploadID: string): Promise<void> => {},
}

const webShell = {
  OpenURL: async (url: string) => {
    window.open(url, '_blank', 'noopener,noreferrer')
  },
  OpenPath: async (path: string) => copyServerPath(path),
  OpenLogDir: async () => copyServerPath(await backendClient.invoke<string>('GetLogDir')),
  OpenAppDataDir: async () => copyServerPath(await backendClient.invoke<string>('GetAppDataDir')),
  OpenGitBackupDir: async () => copyServerPath(await backendClient.invoke<string>('GetAppDataDir')),
  OpenMemoryInEditor: async (type: string, name: string) => {
    const root = await backendClient.invoke<string>('GetAppDataDir')
    const path = type === 'main'
      ? `${root}/memory/main.md`
      : `${root}/memory/rules/${name}.md`
    await copyServerPath(path)
  },
  GetAppVersion: () => backendClient.invoke<string>('GetAppVersion'),
  GetAppDataDir: () => backendClient.invoke<string>('GetAppDataDir'),
  GetLogDir: () => backendClient.invoke<string>('GetLogDir'),
  OpenFolderDialog: (defaultDir: string) => requestDirectory(defaultDir),
  DownloadAppUpdate: async (url: string) => {
    window.open(url, '_blank', 'noopener,noreferrer')
    toast('服务器模式请下载新版本二进制后手动替换并重启服务')
  },
  ApplyAppUpdate: async () => {
    toast('服务器模式不支持应用内替换二进制，请手动更新后重启服务')
  },
  PrepareImportPrompts: async (): Promise<any> => {
    const files = await pickFiles({ accept: '.json,application/json', multiple: false })
    if (!files.length) return { sessionId: '' }
    const content = await files[0].text()
    return backendClient.invoke('PrepareImportPromptsFromUpload', [content])
  },
  ExportPromptsByNames: async (names: string[]): Promise<string> => {
    const content = await backendClient.invoke<string>('ExportPromptsToBytes', [names])
    const blob = new Blob([content], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = `skillflow-prompts-${new Date().toISOString().slice(0, 16).replace(/[-:T]/g, '')}.json`
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    URL.revokeObjectURL(url)
    return anchor.download
  },
  ListServerDirectory: (dir: string) => backendClient.invoke<any[]>('ListServerDirectory', [dir]),
  UploadDirectory: async () => {
    const files = await pickFiles({ directory: true })
    const uploaded = await uploadFiles('directory', files)
    toast(`已上传 ${files.length} 个文件，正在导入…`)
    return uploaded
  },
  CleanupUploadDir: async (uploadID: string) => {
    if (uploadID) await backendClient.invoke<void>('CleanupUploadDir', [uploadID])
  },
}

export const shell = isWeb ? webShell : wailsShell
export const register: WailsEventRegister = isWeb ? createWebEventRegister() : EventsOn

// Exposed for the directory picker component.
export const listServerDirectory = shell.ListServerDirectory

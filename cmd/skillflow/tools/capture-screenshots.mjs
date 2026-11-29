// Capture UI screenshots of the SkillFlow headless server for the READMEs.
// Usage: SKILLFLOW_TOKEN=<token> node cmd/skillflow/tools/capture-screenshots.mjs
// Requires Chrome/Edge installed on the host. Uses raw CDP over WebSocket (no npm deps).
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const BASE = process.env.SKILLFLOW_BASE || 'http://192.168.85.2:7390'
const TOKEN = process.env.SKILLFLOW_TOKEN || ''
const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')
const OUT = path.join(REPO_ROOT, 'docs', 'screenshots')
const PORT = 9333
const VIEWPORT = { width: 1440, height: 900 }

const CHROME_CANDIDATES = [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
]

function findChrome() {
  for (const c of CHROME_CANDIDATES) if (fs.existsSync(c)) return c
  throw new Error('Chrome/Edge not found; set CHROME_PATH')
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function waitForEndpoint(timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`http://127.0.0.1:${PORT}/json/version`)
      if (res.ok) return await res.json()
    } catch {}
    await sleep(200)
  }
  throw new Error('CDP endpoint did not start')
}

class CDP {
  constructor(ws) {
    this.ws = ws
    this.id = 0
    this.pending = new Map()
    ws.addEventListener('message', (ev) => {
      const msg = JSON.parse(ev.data)
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id)
        this.pending.delete(msg.id)
        if (msg.error) reject(new Error(JSON.stringify(msg.error)))
        else resolve(msg.result)
      }
    })
  }
  send(method, params = {}) {
    const id = ++this.id
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject })
      this.ws.send(JSON.stringify({ id, method, params }))
    })
  }
  async eval(expression) {
    const r = await this.send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
    })
    if (r.exceptionDetails) {
      throw new Error('eval failed: ' + JSON.stringify(r.exceptionDetails))
    }
    return r.result?.value
  }
}

const PAGES = [
  { key: 'dashboard', route: '/', wait: 2200 },
  { key: 'prompts', route: '/prompts', wait: 1800 },
  { key: 'memory', route: '/memory', wait: 1800 },
  { key: 'subagents', route: '/subagents', wait: 1800 },
  { key: 'starred', route: '/starred', wait: 1800 },
  { key: 'backup', route: '/backup', wait: 1800 },
  { key: 'settings', route: '/settings', wait: 1600 },
]

async function main() {
  if (!TOKEN) throw new Error('SKILLFLOW_TOKEN is required')
  const chrome = process.env.CHROME_PATH || findChrome()
  const profile = fs.mkdtempSync(path.join(os.tmpdir(), 'skillflow-shot-'))
  const proc = spawn(chrome, [
    `--remote-debugging-port=${PORT}`,
    `--user-data-dir=${profile}`,
    '--headless=new',
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-gpu',
    '--hide-scrollbars',
    `--window-size=${VIEWPORT.width},${VIEWPORT.height}`,
    'about:blank',
  ], { stdio: 'ignore' })

  try {
    await waitForEndpoint()
    const targets = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json()
    const page = targets.find((t) => t.type === 'page')
    if (!page) throw new Error('no page target')
    const ws = new WebSocket(page.webSocketDebuggerUrl)
    await new Promise((resolve, reject) => {
      ws.addEventListener('open', resolve, { once: true })
      ws.addEventListener('error', reject, { once: true })
    })
    const cdp = new CDP(ws)
    await cdp.send('Page.enable')
    await cdp.send('Runtime.enable')
    await cdp.send('Emulation.setDeviceMetricsOverride', {
      width: VIEWPORT.width,
      height: VIEWPORT.height,
      deviceScaleFactor: 1,
      mobile: false,
    })

    // Login once via the session API; the HttpOnly cookie is kept in this profile.
    await cdp.send('Page.navigate', { url: BASE + '/' })
    await sleep(1200)
    const login = await cdp.eval(`fetch(${JSON.stringify(BASE + '/api/session')}, {
      method: 'POST', credentials: 'same-origin',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({token: ${JSON.stringify(TOKEN)}})
    }).then(r => r.text())`)
    console.log('login:', login)
    if (!String(login).includes('true')) throw new Error('login failed')

    for (const lang of ['zh', 'en']) {
      const dir = path.join(OUT, lang)
      fs.mkdirSync(dir, { recursive: true })
      await cdp.eval(`localStorage.setItem('skillflow-lang', ${JSON.stringify(lang)}); true`)
      for (const pageCfg of PAGES) {
        await cdp.send('Page.navigate', { url: BASE + pageCfg.route })
        await sleep(pageCfg.wait)
        // Wait until the React app has painted non-empty text.
        for (let i = 0; i < 10; i++) {
          const len = await cdp.eval('document.body ? document.body.innerText.trim().length : 0')
          if (len > 40) break
          await sleep(300)
        }
        await sleep(400)
        const shot = await cdp.send('Page.captureScreenshot', {
          format: 'png',
          captureBeyondViewport: true,
        })
        const file = path.join(dir, `${pageCfg.key}.png`)
        fs.writeFileSync(file, Buffer.from(shot.data, 'base64'))
        console.log(`saved ${file}`)
      }
    }

    // Login page screenshot: clear cookie, reload root.
    await cdp.send('Network.enable').catch(() => {})
    await cdp.send('Network.deleteCookies', { name: 'skillflow_session', url: BASE }).catch(() => {})
    await cdp.send('Page.navigate', { url: BASE + '/' })
    await sleep(1500)
    const loginShot = await cdp.send('Page.captureScreenshot', {
      format: 'png',
      captureBeyondViewport: true,
    })
    fs.writeFileSync(path.join(OUT, 'login.png'), Buffer.from(loginShot.data, 'base64'))
    console.log(`saved ${path.join(OUT, 'login.png')}`)

    ws.close()
  } finally {
    proc.kill('SIGKILL')
    try { fs.rmSync(profile, { recursive: true, force: true }) } catch {}
  }
}

main().catch((e) => {
  console.error(e)
  process.exit(1)
})

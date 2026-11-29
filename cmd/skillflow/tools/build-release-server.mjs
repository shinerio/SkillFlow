import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// Packages the already built server binaries into release tarballs together
// with the systemd unit and README. Run `make build-server` first.

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(appDir, '..', '..')
const binaryDir = path.join(appDir, 'build', 'bin', 'server')
const outputDir = path.resolve(repoRoot, process.env.RELEASE_DIR || 'build/release')
const version = (process.env.VERSION || '').trim()
if (!version) throw new Error('VERSION is required (for example v1.0.12)')

fs.mkdirSync(outputDir, { recursive: true })
const stageRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'skillflow-release-'))
const docsDir = path.join(repoRoot, 'docs', 'server')

function tar(args, cwd) {
  const result = spawnSync('tar', args, { cwd, stdio: 'inherit' })
  if (result.error || result.status !== 0) throw result.error ?? new Error(`tar failed with ${result.status}`)
}

for (const arch of ['amd64', 'arm64']) {
  const binary = path.join(binaryDir, `skillflow-server_linux_${arch}`)
  if (!fs.existsSync(binary)) throw new Error(`missing binary: ${binary}`)
  const stage = path.join(stageRoot, arch)
  fs.mkdirSync(stage, { recursive: true })
  for (const name of ['skillflow-server.service', 'README-server.md']) {
    fs.copyFileSync(path.join(docsDir, name), path.join(stage, name))
  }
  fs.copyFileSync(binary, path.join(stage, 'skillflow-server'))
  fs.chmodSync(path.join(stage, 'skillflow-server'), 0o755)
  const output = path.join(outputDir, `skillflow-server_${version}_linux_${arch}.tar.gz`)
  // Git Bash tar treats "D:" as a remote host unless --force-local is set.
  tar(['--force-local', '-czf', output, '-C', stage, '.'], repoRoot)
  console.log(`[build-release-server] ${output}`)
}

fs.rmSync(stageRoot, { recursive: true, force: true })

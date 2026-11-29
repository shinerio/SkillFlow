import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// Builds the headless Linux server binaries (go build -tags server) for every
// supported architecture. The Wails CLI is not involved: the server build has
// no cgo, webkit, or X11 dependency, so it cross-compiles from any host.
//
// Usage: node cmd/skillflow/tools/build-server.mjs [--arch amd64,arm64] [--goos linux]
// Environment:
//   WAILS_BUILD_TAGS  extra Go build tags (for example provider selection tags)
//   VERSION           version string embedded through -X main.Version

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const appDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(appDir, '..', '..')

const DEFAULT_ARCHS = ['amd64', 'arm64']
const DEFAULT_GOOS = 'linux'
const SERVER_TAG = 'server'

export function parseServerBuildArgs(argv) {
  const options = { archs: DEFAULT_ARCHS, goos: DEFAULT_GOOS }
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '--arch') {
      i += 1
      if (!argv[i]) throw new Error('--arch requires a value such as amd64 or amd64,arm64')
      options.archs = argv[i].split(',').map((item) => item.trim()).filter(Boolean)
    } else if (arg === '--goos') {
      i += 1
      if (!argv[i]) throw new Error('--goos requires a value')
      options.goos = argv[i]
    } else {
      throw new Error(`unknown argument: ${arg}`)
    }
  }
  if (options.archs.length === 0) {
    throw new Error('--arch requires at least one architecture')
  }
  return options
}

// Pure plan builder: unit-tested without invoking the Go toolchain.
export function computeServerBuildPlan({ goos, arch, extraTags, version, outputDir, repoRoot: root }) {
  const tags = [SERVER_TAG, ...(extraTags || []).filter(Boolean)].join(' ')
  const ldflags = ['-s', '-w']
  if (version) {
    ldflags.push(`-X main.Version=${version}`)
  }
  const binaryName = `skillflow-server_${goos}_${arch}${goos === 'windows' ? '.exe' : ''}`
  const output = path.join(outputDir, binaryName)
  const packageDir = './' + path.relative(path.resolve(root), appDir).split(path.sep).join('/')
  return {
    arch,
    output,
    env: { CGO_ENABLED: '0', GOOS: goos, GOARCH: arch },
    args: ['build', '-tags', tags, '-trimpath', '-ldflags', ldflags.join(' '), '-o', output, packageDir],
  }
}

export function frontendIndexExists() {
  return fs.existsSync(path.join(appDir, 'frontend', 'dist', 'index.html'))
}

export function defaultServerOutputDir() {
  return path.join(appDir, 'build', 'bin', 'server')
}

export function runServerBuild(step) {
  const result = spawnSync('go', step.args, {
    cwd: repoRoot,
    env: { ...process.env, ...step.env },
    stdio: 'inherit',
  })
  if (result.error) {
    throw result.error
  }
  return result.status === 0
}

function main() {
  const options = parseServerBuildArgs(process.argv.slice(2))
  if (!frontendIndexExists()) {
    console.error(
      '[build-server] frontend bundle not found at cmd/skillflow/frontend/dist/index.html.\n' +
        '  The server binary embeds the same frontend as the desktop app.\n' +
        '  Run "npm run build" in cmd/skillflow/frontend (or "make build-server", which does it) first.',
    )
    process.exit(1)
  }

  const extraTags = (process.env.WAILS_BUILD_TAGS || '').split(',').map((item) => item.trim()).filter(Boolean)
  const outputDir = defaultServerOutputDir()
  fs.mkdirSync(outputDir, { recursive: true })
  for (const arch of options.archs) {
    const step = computeServerBuildPlan({
      goos: options.goos,
      arch,
      extraTags,
      version: process.env.VERSION || '',
      outputDir,
      repoRoot,
    })
    console.log(`[build-server] ${options.goos}/${arch} -> ${path.relative(repoRoot, step.output)}`)
    if (!runServerBuild(step)) {
      process.exit(1)
    }
  }
  console.log('[build-server] done')
}

if (process.argv[1] && path.resolve(process.argv[1]) === __filename) {
  main()
}

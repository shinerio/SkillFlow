import test from 'node:test'
import assert from 'node:assert/strict'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const { parseServerBuildArgs, computeServerBuildPlan } = await import('./build-server.mjs')

// The real module resolves the package path from its own location, so the
// plan must be computed against the real repository root.
const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')

test('parseServerBuildArgs defaults to linux amd64 and arm64', () => {
  assert.deepEqual(parseServerBuildArgs([]), { archs: ['amd64', 'arm64'], goos: 'linux' })
})

test('parseServerBuildArgs accepts an explicit architecture list and goos', () => {
  assert.deepEqual(parseServerBuildArgs(['--arch', ' amd64 , arm64 ', '--goos', 'darwin']), {
    archs: ['amd64', 'arm64'],
    goos: 'darwin',
  })
})

test('parseServerBuildArgs rejects malformed input', () => {
  assert.throws(() => parseServerBuildArgs(['--arch']), /requires a value/)
  assert.throws(() => parseServerBuildArgs(['--arch', ' , ']), /at least one architecture/)
  assert.throws(() => parseServerBuildArgs(['--goos']), /requires a value/)
  assert.throws(() => parseServerBuildArgs(['--unknown']), /unknown argument/)
})

test('computeServerBuildPlan builds the server tag with cgo disabled for the target platform', () => {
  const step = computeServerBuildPlan({
    goos: 'linux',
    arch: 'arm64',
    extraTags: ['provider_select', '', 'backup_aws'],
    version: 'v1.2.3',
    outputDir: 'out',
    repoRoot,
  })

  assert.equal(step.env.CGO_ENABLED, '0')
  assert.equal(step.env.GOOS, 'linux')
  assert.equal(step.env.GOARCH, 'arm64')
  assert.match(step.output, /skillflow-server_linux_arm64$/)
  assert.equal(step.output.endsWith('.exe'), false)

  const tagsIndex = step.args.indexOf('-tags')
  assert.equal(step.args[tagsIndex + 1], 'server provider_select backup_aws')
  const ldflagsIndex = step.args.indexOf('-ldflags')
  assert.equal(step.args[ldflagsIndex + 1], '-s -w -X main.Version=v1.2.3')
  assert.ok(step.args.includes('-trimpath'))
  assert.equal(step.args.at(-1), './cmd/skillflow')
})

test('computeServerBuildPlan omits the version flag and uses an exe suffix on windows', () => {
  const step = computeServerBuildPlan({
    goos: 'windows',
    arch: 'amd64',
    extraTags: [],
    version: '',
    outputDir: 'out',
    repoRoot,
  })

  assert.match(step.output, /skillflow-server_windows_amd64\.exe$/)
  const ldflagsIndex = step.args.indexOf('-ldflags')
  assert.equal(step.args[ldflagsIndex + 1], '-s -w')
})

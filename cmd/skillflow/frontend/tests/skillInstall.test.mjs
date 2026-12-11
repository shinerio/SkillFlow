import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildSkillInstallRows,
  diffSkillInstallSelection,
  hasSkillInstallChanges,
  initialSkillInstallSelection,
  normalizeSkillInstallMode,
  summarizeDeleteImpact,
  summarizeInstalledAgents,
  summarizeSkillInstallDiff,
} from '../.tmp-tests/src/lib/skillInstall.js'

const targets = [
  { agentName: 'claude-code', dir: '/home/u/.claude/skills', dirExists: true },
  { agentName: 'codex', dir: '/home/u/.codex/skills', dirExists: false },
  { agentName: 'opencode', dir: '/home/u/.config/opencode/skills', dirExists: true },
]

const statuses = [
  {
    agentName: 'claude-code', dir: '/home/u/.claude/skills', dirExists: true,
    installed: true, mode: 'symlink', unmanagedExists: false, foreignLink: false,
    nameConflict: false,
  },
  {
    agentName: 'codex', dir: '/home/u/.codex/skills', dirExists: false,
    installed: false, unmanagedExists: true, foreignLink: false,
    nameConflict: false,
  },
  {
    agentName: 'opencode', dir: '/home/u/.config/opencode/skills', dirExists: true,
    installed: false, unmanagedExists: false, foreignLink: false,
    nameConflict: true, conflictSkillId: 'other-skill',
  },
]

test('normalizeSkillInstallMode defaults to symlink and only accepts copy', () => {
  assert.equal(normalizeSkillInstallMode(undefined), 'symlink')
  assert.equal(normalizeSkillInstallMode(null), 'symlink')
  assert.equal(normalizeSkillInstallMode(''), 'symlink')
  assert.equal(normalizeSkillInstallMode('bogus'), 'symlink')
  assert.equal(normalizeSkillInstallMode('symlink'), 'symlink')
  assert.equal(normalizeSkillInstallMode('copy'), 'copy')
})

test('buildSkillInstallRows merges targets with install-record status', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  assert.deepEqual(rows.map(row => row.agentName), ['claude-code', 'codex', 'opencode'])
  assert.equal(rows[0].installed, true)
  assert.equal(rows[0].mode, 'symlink')
  assert.equal(rows[1].installed, false)
  assert.equal(rows[1].mode, null)
  assert.equal(rows[1].unmanagedExists, true)
  assert.equal(rows[2].nameConflict, true)
  assert.equal(rows[2].conflictSkillId, 'other-skill')
})

test('buildSkillInstallRows treats agents without a status entry as not installed', () => {
  const rows = buildSkillInstallRows(targets, [])
  assert.ok(rows.every(row => !row.installed && row.mode === null && !row.nameConflict))
})

test('initialSkillInstallSelection preselects recorded installs only', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  assert.deepEqual([...initialSkillInstallSelection(rows)], ['claude-code'])
})

test('diffSkillInstallSelection installs newly checked and uninstalls unchecked records', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  const initial = initialSkillInstallSelection(rows)
  const next = new Set(['codex'])
  const diff = diffSkillInstallSelection(initial, next, rows)
  assert.deepEqual(diff, { toInstall: ['codex'], toUninstall: ['claude-code'] })
  assert.equal(hasSkillInstallChanges(diff), true)
})

test('diffSkillInstallSelection never installs into a name-conflict row', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  const initial = initialSkillInstallSelection(rows)
  const next = new Set(['claude-code', 'opencode'])
  const diff = diffSkillInstallSelection(initial, next, rows)
  assert.deepEqual(diff, { toInstall: [], toUninstall: [] })
  assert.equal(hasSkillInstallChanges(diff), false)
})

test('diffSkillInstallSelection ignores unchecked rows that were never installed', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  const initial = initialSkillInstallSelection(rows)
  const diff = diffSkillInstallSelection(initial, new Set(), rows)
  assert.deepEqual(diff, { toInstall: [], toUninstall: ['claude-code'] })
})

test('summarizeSkillInstallDiff counts copy vs symlink removals and unmanaged overwrites', () => {
  const rows = buildSkillInstallRows(targets, [
    { ...statuses[0], mode: 'copy' },
    { ...statuses[1], installed: true, mode: 'symlink', unmanagedExists: false },
    statuses[2],
  ])
  const initial = initialSkillInstallSelection(rows)
  const next = new Set(['opencode'])
  const diff = diffSkillInstallSelection(initial, next, rows)
  // opencode is name-conflict blocked, so nothing installs; both records uninstall.
  const summary = summarizeSkillInstallDiff(diff, rows)
  assert.deepEqual(summary, {
    installCount: 0,
    uninstallCount: 2,
    copyRemovalCount: 1,
    symlinkRemovalCount: 1,
    unmanagedOverwriteCount: 0,
  })
})

test('summarizeSkillInstallDiff flags unmanaged content about to be replaced', () => {
  const rows = buildSkillInstallRows(targets, statuses)
  const diff = { toInstall: ['codex'], toUninstall: [] }
  const summary = summarizeSkillInstallDiff(diff, rows)
  assert.equal(summary.installCount, 1)
  assert.equal(summary.unmanagedOverwriteCount, 1)
})

test('summarizeInstalledAgents caps the card icon row at four with overflow', () => {
  const agents = ['a', 'b', 'c', 'd', 'e', 'f']
  assert.deepEqual(summarizeInstalledAgents(agents), {
    visibleAgents: ['a', 'b', 'c', 'd'],
    overflowCount: 2,
    installed: true,
  })
})

test('summarizeInstalledAgents reports not-installed for empty records', () => {
  assert.deepEqual(summarizeInstalledAgents([]), {
    visibleAgents: [],
    overflowCount: 0,
    installed: false,
  })
})

test('summarizeDeleteImpact counts removed links and kept copies across skills', () => {
  const skills = [
    { id: 'a', installedModes: { 'claude-code': 'symlink', codex: 'copy' } },
    { id: 'b', installedModes: { 'claude-code': 'symlink' } },
    { id: 'c', installedModes: {} },
  ]
  assert.deepEqual(summarizeDeleteImpact(skills, ['a', 'b']), {
    skillCount: 2,
    linkInstallCount: 2,
    copyInstallCount: 1,
  })
})

test('summarizeDeleteImpact handles missing modes and empty selection', () => {
  const skills = [{ id: 'a' }, { id: 'b', installedModes: null }]
  assert.deepEqual(summarizeDeleteImpact(skills, ['a', 'b']), {
    skillCount: 2,
    linkInstallCount: 0,
    copyInstallCount: 0,
  })
  assert.deepEqual(summarizeDeleteImpact(skills, []), {
    skillCount: 0,
    linkInstallCount: 0,
    copyInstallCount: 0,
  })
})

import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildRemoteTargetKey,
  formatTargetLabel,
  groupTargetsByHost,
  isRemoteTargetKey,
  LOCAL_HOST_ID,
  parseTargetKey,
  summarizeLocalAndRemoteTargets,
  buildRemoteCustomAgentProfile,
  updateRemoteAgentPushDir,
  validateRemoteCustomAgentDraft,
} from '../.tmp-tests/src/lib/remoteHosts.js'

test('parseTargetKey and buildRemoteTargetKey preserve local compatibility', () => {
  assert.equal(buildRemoteTargetKey(LOCAL_HOST_ID, 'claude-code'), 'claude-code')
  assert.equal(buildRemoteTargetKey('h_1234', 'claude-code'), 'remote:h_1234:claude-code')

  assert.deepEqual(parseTargetKey('claude-code'), {
    hostId: LOCAL_HOST_ID,
    agentName: 'claude-code',
    isLocal: true,
  })
  assert.deepEqual(parseTargetKey('remote:h_1234:claude-code'), {
    hostId: 'h_1234',
    agentName: 'claude-code',
    isLocal: false,
  })
  assert.equal(isRemoteTargetKey('claude-code'), false)
  assert.equal(isRemoteTargetKey('remote:h_1234:claude-code'), true)
})

test('formatTargetLabel resolves host names', () => {
  const names = new Map([['h_1234', 'Prod GPU']])
  assert.equal(formatTargetLabel('codex', names), 'codex')
  assert.equal(formatTargetLabel('remote:h_1234:codex', names), 'Prod GPU / codex')
})

test('groupTargetsByHost places local first and groups remote hosts cleanly', () => {
  const groups = groupTargetsByHost(
    [
      { agentName: 'remote:h_2:codex', hostId: 'h_2', hostName: 'Beta', isLocal: false, hostState: 'disconnected' },
      { agentName: 'claude-code', hostId: 'local', isLocal: true, hostState: 'connected' },
      { agentName: 'remote:h_1:claude-code', hostId: 'h_1', hostName: 'Alpha', isLocal: false, hostState: 'connected' },
      { agentName: 'remote:h_1:codex', hostId: 'h_1', hostName: 'Alpha', isLocal: false, hostState: 'connected' },
    ],
    'Local',
  )
  assert.equal(groups.length, 3)
  assert.equal(groups[0].isLocal, true)
  assert.equal(groups[0].hostName, 'Local')
  assert.equal(groups[1].hostName, 'Alpha')
  assert.equal(groups[1].items.length, 2)
  assert.equal(groups[2].hostName, 'Beta')
})

test('summarizeLocalAndRemoteTargets counts local and remote separately', () => {
  assert.deepEqual(
    summarizeLocalAndRemoteTargets(['claude-code', 'codex', 'remote:h_1:claude-code']),
    { localCount: 2, remoteCount: 1 },
  )
})

test('validateRemoteCustomAgentDraft and buildRemoteCustomAgentProfile validate and build custom remote agents', () => {
  const existing = [{ name: 'claude-code' }]
  assert.deepEqual(
    validateRemoteCustomAgentDraft(
      { name: ' ', pushDir: '~/.my/skills', scanDirs: [], memoryPath: '', rulesDir: '', agentsDir: '', mcpConfigPath: '' },
      existing,
    ),
    { ok: false, reason: 'name_required' },
  )
  assert.deepEqual(
    validateRemoteCustomAgentDraft(
      { name: 'my-agent', pushDir: '', scanDirs: [], memoryPath: '', rulesDir: '', agentsDir: '', mcpConfigPath: '' },
      existing,
    ),
    { ok: false, reason: 'path_required' },
  )
  assert.deepEqual(
    validateRemoteCustomAgentDraft(
      { name: 'Claude-Code', pushDir: '~/.cc/skills', scanDirs: [], memoryPath: '', rulesDir: '', agentsDir: '', mcpConfigPath: '' },
      existing,
    ),
    { ok: false, reason: 'duplicate_name' },
  )

  const draft = {
    name: '  my-agent  ',
    pushDir: ' ~/.my/skills ',
    scanDirs: [],
    memoryPath: ' ~/.my/AGENTS.md ',
    rulesDir: ' ~/.my/rules ',
    agentsDir: ' ~/.my/agents ',
    mcpConfigPath: ' ~/.my/mcp.json ',
    hooksConfigPath: ' ~/.my/hooks.json ',
  }
  assert.deepEqual(validateRemoteCustomAgentDraft(draft, existing), { ok: true })
  assert.deepEqual(buildRemoteCustomAgentProfile(draft), {
    name: 'my-agent',
    kind: 'custom',
    pushDir: '~/.my/skills',
    scanDirs: ['~/.my/skills'],
    memoryPath: '~/.my/AGENTS.md',
    rulesDir: '~/.my/rules',
    agentsDir: '~/.my/agents',
    mcpConfigPath: '~/.my/mcp.json',
    hooksConfigPath: '~/.my/hooks.json',
    enabled: true,
    custom: true,
  })
})

test('updateRemoteAgentPushDir preserves custom multi-dir scanDirs and syncs default single scanDir', () => {
  const single = {
    name: 'custom-1',
    kind: 'custom',
    pushDir: '~/.a/skills',
    scanDirs: ['~/.a/skills'],
    memoryPath: '',
    rulesDir: '',
    agentsDir: '',
    mcpConfigPath: '',
    enabled: true,
    custom: true,
  }
  assert.deepEqual(updateRemoteAgentPushDir(single, '~/.b/skills').scanDirs, ['~/.b/skills'])

  const multi = { ...single, scanDirs: ['~/.a/skills', '~/.extra/skills'] }
  assert.deepEqual(updateRemoteAgentPushDir(multi, '~/.b/skills').scanDirs, ['~/.a/skills', '~/.extra/skills'])
})

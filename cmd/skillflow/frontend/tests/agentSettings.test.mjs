import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildCustomAgentProfile,
  createEmptyCustomAgentDraft,
  validateCustomAgentDraft,
} from '../.tmp-tests/src/lib/agentSettings.js'

test('createEmptyCustomAgentDraft returns blank required fields', () => {
  assert.deepEqual(createEmptyCustomAgentDraft(), {
    name: '',
    pushDir: '',
    scanDirs: [],
    memoryPath: '',
    rulesDir: '',
    agentsDir: '',
    mcpConfigPath: '',
    hooksConfigPath: '',
  })
})

test('buildCustomAgentProfile keeps explicit scanDirs when provided', () => {
  assert.deepEqual(
    buildCustomAgentProfile({
      name: '  custom-agent  ',
      pushDir: '  /tmp/skills  ',
      scanDirs: ['  /tmp/scan-a  ', '', ' /tmp/scan-b '],
      memoryPath: '  /tmp/agent/AGENTS.md  ',
      rulesDir: '  /tmp/agent/rules  ',
      agentsDir: '  /tmp/agent/agents  ',
      mcpConfigPath: '  /tmp/agent/mcp.json  ',
      hooksConfigPath: '  /tmp/agent/hooks.json  ',
    }),
    {
      name: 'custom-agent',
      pushDir: '/tmp/skills',
      scanDirs: ['/tmp/scan-a', '/tmp/scan-b'],
      memoryPath: '/tmp/agent/AGENTS.md',
      rulesDir: '/tmp/agent/rules',
      agentsDir: '/tmp/agent/agents',
      mcpConfigPath: '/tmp/agent/mcp.json',
      hooksConfigPath: '/tmp/agent/hooks.json',
      enabled: true,
      custom: true,
    },
  )
})

test('buildCustomAgentProfile falls back to pushDir when scanDirs are blank', () => {
  assert.deepEqual(
    buildCustomAgentProfile({
      name: '  custom-agent  ',
      pushDir: '  /tmp/skills  ',
      scanDirs: ['   ', ''],
      memoryPath: '  /tmp/agent/AGENTS.md  ',
      rulesDir: '  /tmp/agent/rules  ',
      agentsDir: '',
      mcpConfigPath: '',
      hooksConfigPath: '',
    }),
    {
      name: 'custom-agent',
      pushDir: '/tmp/skills',
      scanDirs: ['/tmp/skills'],
      memoryPath: '/tmp/agent/AGENTS.md',
      rulesDir: '/tmp/agent/rules',
      agentsDir: '',
      mcpConfigPath: '',
      hooksConfigPath: '',
      enabled: true,
      custom: true,
    },
  )
})

test('validateCustomAgentDraft rejects duplicate names', () => {
  assert.deepEqual(
    validateCustomAgentDraft(
      {
        name: '  Codex  ',
        pushDir: '/tmp/skills',
        memoryPath: '/tmp/AGENTS.md',
        rulesDir: '/tmp/rules',
      },
      [{ name: 'codex' }],
    ),
    { ok: false, reason: 'duplicate_name' },
  )
})

test('validateCustomAgentDraft requires all fields', () => {
  assert.deepEqual(
    validateCustomAgentDraft(
      {
        name: 'custom-agent',
        pushDir: '',
        memoryPath: '/tmp/AGENTS.md',
        rulesDir: '/tmp/rules',
      },
      [],
    ),
    { ok: false, reason: 'required_fields' },
  )
})

import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildToolSkillsNavItems,
  getSettledValue,
  getToolSkillsSearchPlaceholder,
  resolveSelectedAgentTarget,
  splitAgentSkillEntries,
} from '../.tmp-tests/src/lib/toolSkillsManagement.js'

test('buildToolSkillsNavItems lists enabled agents without an All entry', () => {
  assert.deepEqual(
    buildToolSkillsNavItems([{ name: 'codex' }, { name: 'claude-code' }]).map(item => item.key),
    ['codex', 'claude-code'],
  )
})

test('resolveSelectedAgentTarget keeps current agent when present and falls back to first agent', () => {
  const agents = [{ name: 'claude-code' }, { name: 'codex' }]
  assert.equal(resolveSelectedAgentTarget('codex', agents), 'codex')
  assert.equal(resolveSelectedAgentTarget('', agents), 'claude-code')
  assert.equal(resolveSelectedAgentTarget('missing', agents), 'claude-code')
  assert.equal(resolveSelectedAgentTarget('codex', []), '')
})

test('splitAgentSkillEntries separates push and scan-only entries', () => {
  const split = splitAgentSkillEntries([
    { name: 'react-expert', pushed: true, seenInAgentScan: true },
    { name: 'go-reviewer', pushed: false, seenInAgentScan: true },
    { name: 'prompt-writer', pushed: false, seenInAgentScan: false },
  ])

  assert.deepEqual(split.pushSkills.map(item => item.name), ['react-expert'])
  assert.deepEqual(split.scanOnlySkills.map(item => item.name), ['go-reviewer'])
})

test('getSettledValue keeps fulfilled values when sibling requests fail', () => {
  assert.deepEqual(
    getSettledValue({ status: 'fulfilled', value: [{ name: 'codex' }] }, []),
    [{ name: 'codex' }],
  )
  assert.deepEqual(
    getSettledValue({ status: 'rejected', reason: new Error('boom') }, []),
    [],
  )
})

test('getToolSkillsSearchPlaceholder maps every agent panel', () => {
  const t = (key) => key
  assert.equal(getToolSkillsSearchPlaceholder('skills', t), 'toolSkills.searchSkillsPlaceholder')
  assert.equal(getToolSkillsSearchPlaceholder('memory', t), 'toolSkills.searchMemoryPlaceholder')
  assert.equal(getToolSkillsSearchPlaceholder('mcp', t), 'toolSkills.searchMcpPlaceholder')
  assert.equal(getToolSkillsSearchPlaceholder('subagents', t), 'toolSkills.searchSubagentsPlaceholder')
})

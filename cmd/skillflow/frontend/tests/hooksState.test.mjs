import test from 'node:test'
import assert from 'node:assert/strict'
import {
  cleanAgentOverrides,
  createKVRow,
  defaultDryRunStdin,
  filterHooksList,
  isValidHookEnvKey,
  kvRowsToMap,
  kvToText,
  mapToKVRows,
  MAX_HOOK_SCRIPT_BYTES,
  parseKVText,
  pickNextSelectedHookID,
  validateUploadedScriptContent,
} from '../.tmp-tests/src/lib/hooksState.js'

test('defaultDryRunStdin emits accurate hook_event_name for post_tool_use and session_end', () => {
  assert.equal(JSON.parse(defaultDryRunStdin('pre_tool_use')).hook_event_name, 'PreToolUse')
  assert.equal(JSON.parse(defaultDryRunStdin('post_tool_use')).hook_event_name, 'PostToolUse')
  assert.equal(JSON.parse(defaultDryRunStdin('session_end')).hook_event_name, 'SessionEnd')
  assert.equal(JSON.parse(defaultDryRunStdin('stop')).hook_event_name, 'Stop')
})

test('parseKVText and kvToText round-trip and flag invalid lines', () => {
  const parsed = parseKVText('# comment\nFOO=bar\nINVALID_LINE\nBAZ=qux=1\n')
  assert.deepEqual(parsed.map, { FOO: 'bar', BAZ: 'qux=1' })
  assert.deepEqual(parsed.invalidLines, [3])
  assert.equal(kvToText(parsed.map), 'BAZ=qux=1\nFOO=bar')
})

test('validateUploadedScriptContent enforces name, size, and binary guards', () => {
  assert.deepEqual(validateUploadedScriptContent('check.sh', 120, '#!/bin/sh\necho ok'), { ok: true })
  assert.deepEqual(validateUploadedScriptContent('../bad.sh', 10, 'x'), { ok: false, reason: 'invalid_name' })
  assert.deepEqual(validateUploadedScriptContent('huge.sh', MAX_HOOK_SCRIPT_BYTES + 1, 'x'), { ok: false, reason: 'too_large' })
  assert.deepEqual(validateUploadedScriptContent('bin.sh', 10, 'abc\0def'), { ok: false, reason: 'binary' })
})

test('pickNextSelectedHookID selects fallback hook after deletion', () => {
  const hooks = [{ id: 'a' }, { id: 'b' }]
  assert.equal(pickNextSelectedHookID(hooks, 'b', false), 'b')
  assert.equal(pickNextSelectedHookID(hooks, 'deleted', false), 'a')
  assert.equal(pickNextSelectedHookID(hooks, null, false), 'a')
  assert.equal(pickNextSelectedHookID(hooks, 'a', true), null)
  assert.equal(pickNextSelectedHookID([], 'a', false), null)
})

test('filterHooksList filters by category and search term', () => {
  const list = [
    { id: 'sec-1', name: 'Secret Guard', category: 'Security', event: 'pre_tool_use', tags: ['secrets'] },
    { id: 'fmt-1', name: 'Auto Format', category: 'Automation', event: 'post_tool_use', tags: ['format'] },
  ]
  assert.equal(filterHooksList(list, '', 'Security').length, 1)
  assert.equal(filterHooksList(list, 'secrets', '__all__')[0].id, 'sec-1')
})

test('cleanAgentOverrides strips empty override objects', () => {
  assert.deepEqual(
    cleanAgentOverrides({
      'claude-code': { command: '  echo hi  ' },
      codex: { command: '   ' },
    }),
    { 'claude-code': { command: 'echo hi' } },
  )
})

test('mapToKVRows locks existing keys, preserves empty values, and includes locked fallback keys', () => {
  const rows = mapToKVRows(
    { SF_REVIEW_RUNNER: 'auto', SF_REVIEW_SKILL: '' },
    ['SF_REVIEW_TOKEN'],
  )
  assert.equal(rows.length, 3)
  assert.deepEqual(
    rows.map(r => ({ key: r.key, value: r.value, keyLocked: r.keyLocked })),
    [
      { key: 'SF_REVIEW_RUNNER', value: 'auto', keyLocked: true },
      { key: 'SF_REVIEW_SKILL', value: '', keyLocked: true },
      { key: 'SF_REVIEW_TOKEN', value: '', keyLocked: true },
    ],
  )
})

test('kvRowsToMap validates env keys, skips blank rows, preserves empty values, and flags duplicates', () => {
  assert.equal(isValidHookEnvKey('SF_REVIEW_RUNNER'), true)
  assert.equal(isValidHookEnvKey('1BAD'), false)
  assert.equal(isValidHookEnvKey('BAD '), false)

  const ok = kvRowsToMap(
    [
      createKVRow('SF_REVIEW_RUNNER', 'claude', true),
      createKVRow('SF_REVIEW_SKILL', '', true),
      createKVRow('', '', false),
    ],
    { isEnvKey: true },
  )
  assert.deepEqual(ok.map, { SF_REVIEW_RUNNER: 'claude', SF_REVIEW_SKILL: '' })
  assert.deepEqual(ok.emptyKeyRows, [])
  assert.deepEqual(ok.invalidKeys, [])
  assert.deepEqual(ok.duplicateKeys, [])

  const bad = kvRowsToMap(
    [
      createKVRow('', 'orphan', false),
      createKVRow('9INVALID', 'x', false),
      createKVRow('X-Api', '1', false),
      createKVRow('x-api', '2', false),
    ],
    { isEnvKey: false, caseInsensitiveKeys: true },
  )
  assert.deepEqual(bad.emptyKeyRows, [1])
  assert.deepEqual(bad.duplicateKeys, ['x-api'])

  const badEnv = kvRowsToMap([createKVRow('9INVALID', 'x', false)], { isEnvKey: true })
  assert.deepEqual(badEnv.invalidKeys, ['9INVALID'])
})

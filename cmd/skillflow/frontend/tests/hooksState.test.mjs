import test from 'node:test'
import assert from 'node:assert/strict'
import {
  cleanAgentOverrides,
  defaultDryRunStdin,
  filterHooksList,
  kvToText,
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

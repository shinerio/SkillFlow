import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildImportMCPPayload,
  buildStarredRepoPath,
  getStarredRepoListState,
  mcpCandidateSelectionKey,
  normalizeStarRepoKind,
  resolveStarredRouteParams,
} from '../.tmp-tests/src/lib/starredRepoListState.js'

test('getStarredRepoListState keeps repo detail in loading state while fetch is in flight', () => {
  assert.equal(
    getStarredRepoListState({ isLoading: true, skillCount: 0 }),
    'loading',
  )
})

test('getStarredRepoListState returns empty only after loading completes with no skills', () => {
  assert.equal(
    getStarredRepoListState({ isLoading: false, skillCount: 0 }),
    'empty',
  )
})

test('getStarredRepoListState returns ready when the repo contains skills', () => {
  assert.equal(
    getStarredRepoListState({ isLoading: false, skillCount: 2 }),
    'ready',
  )
})

test('normalizeStarRepoKind normalizes valid kinds and falls back to skill', () => {
  assert.equal(normalizeStarRepoKind('skill'), 'skill')
  assert.equal(normalizeStarRepoKind('subagent'), 'subagent')
  assert.equal(normalizeStarRepoKind('MCP'), 'mcp')
  assert.equal(normalizeStarRepoKind(''), 'skill')
  assert.equal(normalizeStarRepoKind('unknown'), 'skill')
})

test('resolveStarredRouteParams supports kind tabs, repo drilldown, and legacy repo routes', () => {
  assert.deepEqual(resolveStarredRouteParams({}), { kind: 'skill', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'subagent' }), { kind: 'subagent', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'mcp' }), { kind: 'mcp', currentRepo: null })
  assert.deepEqual(
    resolveStarredRouteParams({ kind: 'mcp', repoEncoded: encodeURIComponent('https://github.com/octo/mcps.git') }),
    { kind: 'mcp', currentRepo: 'https://github.com/octo/mcps.git' },
  )
  assert.deepEqual(
    resolveStarredRouteParams({ kind: encodeURIComponent('https://github.com/octo/skills.git') }),
    { kind: 'skill', currentRepo: 'https://github.com/octo/skills.git' },
  )
})

test('buildStarredRepoPath builds clean routes for each repo kind', () => {
  assert.equal(buildStarredRepoPath('skill'), '/starred')
  assert.equal(buildStarredRepoPath('subagent'), '/starred/subagent')
  assert.equal(buildStarredRepoPath('mcp'), '/starred/mcp')
  assert.equal(
    buildStarredRepoPath('subagent', 'https://github.com/octo/agents.git'),
    `/starred/subagent/${encodeURIComponent('https://github.com/octo/agents.git')}`,
  )
})

test('buildImportMCPPayload maps selected keys to repoUrl and candidateId pairs', () => {
  const items = [
    { repoUrl: 'https://github.com/octo/mcps.git', id: '.mcp.json::github' },
    { repoUrl: 'https://github.com/octo/mcps.git', id: 'src/memory/README.md::memory' },
  ]
  const selected = new Set([mcpCandidateSelectionKey(items[1])])
  assert.deepEqual(buildImportMCPPayload(selected, items), [
    { repoUrl: 'https://github.com/octo/mcps.git', candidateId: 'src/memory/README.md::memory' },
  ])
})

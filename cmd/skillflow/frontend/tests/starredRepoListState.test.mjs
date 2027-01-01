import test from 'node:test'
import assert from 'node:assert/strict'
import {
  UNCATEGORIZED_SUBGROUP,
  buildImportMCPPayload,
  buildStarredRepoPath,
  countStarReposBySubGroup,
  filterStarItemsByVisibleRepos,
  filterStarReposBySearch,
  filterStarReposBySubGroup,
  getStarredRepoListState,
  isBuiltinStarRepoKind,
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

test('normalizeStarRepoKind normalizes built-in and custom group IDs and rejects invalid values', () => {
  assert.equal(normalizeStarRepoKind('skill'), 'skill')
  assert.equal(normalizeStarRepoKind('subagent'), 'subagent')
  assert.equal(normalizeStarRepoKind('MCP'), 'mcp')
  assert.equal(normalizeStarRepoKind('HOOK'), 'hook')
  assert.equal(normalizeStarRepoKind('custom-a1b2c3d4'), 'custom-a1b2c3d4')
  assert.equal(normalizeStarRepoKind(''), 'skill')
  assert.equal(normalizeStarRepoKind('all'), 'skill')
  assert.equal(normalizeStarRepoKind('https://github.com/octo/skills'), 'skill')
  assert.equal(isBuiltinStarRepoKind('skill'), true)
  assert.equal(isBuiltinStarRepoKind('hook'), true)
  assert.equal(isBuiltinStarRepoKind('custom-a1b2c3d4'), false)
})

test('resolveStarredRouteParams supports built-in tabs, custom groups, repo drilldown, and legacy repo routes', () => {
  assert.deepEqual(resolveStarredRouteParams({}), { kind: 'skill', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'subagent' }), { kind: 'subagent', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'mcp' }), { kind: 'mcp', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'hook' }), { kind: 'hook', currentRepo: null })
  assert.deepEqual(resolveStarredRouteParams({ kind: 'custom-a1b2c3d4' }), { kind: 'custom-a1b2c3d4', currentRepo: null })
  assert.deepEqual(
    resolveStarredRouteParams({ kind: 'mcp', repoEncoded: encodeURIComponent('https://github.com/octo/mcps.git') }),
    { kind: 'mcp', currentRepo: 'https://github.com/octo/mcps.git' },
  )
  assert.deepEqual(
    resolveStarredRouteParams({ kind: encodeURIComponent('https://github.com/octo/skills.git') }),
    { kind: 'skill', currentRepo: 'https://github.com/octo/skills.git' },
  )
})

test('buildStarredRepoPath builds clean routes for built-in and custom repo kinds', () => {
  assert.equal(buildStarredRepoPath('skill'), '/starred')
  assert.equal(buildStarredRepoPath('subagent'), '/starred/subagent')
  assert.equal(buildStarredRepoPath('mcp'), '/starred/mcp')
  assert.equal(buildStarredRepoPath('hook'), '/starred/hook')
  assert.equal(buildStarredRepoPath('custom-1234'), '/starred/custom-1234')
  assert.equal(
    buildStarredRepoPath('subagent', 'https://github.com/octo/agents.git'),
    `/starred/subagent/${encodeURIComponent('https://github.com/octo/agents.git')}`,
  )
})

test('subgroup counting, filtering, search, and flat-item filtering work together', () => {
  const repos = [
    { url: 'https://github.com/a/one', name: 'a/one', subGroup: 'Official', note: 'Main skill repo' },
    { url: 'https://github.com/a/two', name: 'a/two', subGroup: 'Tools', note: 'CLI helpers' },
    { url: 'https://github.com/a/three', name: 'a/three', subGroup: '', note: '' },
  ]
  const counts = countStarReposBySubGroup(repos)
  assert.equal(counts.total, 3)
  assert.equal(counts.uncategorized, 1)
  assert.equal(counts.bySubGroup['official'], 1)
  assert.equal(counts.bySubGroup['tools'], 1)

  assert.equal(filterStarReposBySubGroup(repos, null).length, 3)
  assert.deepEqual(
    filterStarReposBySubGroup(repos, UNCATEGORIZED_SUBGROUP).map(r => r.name),
    ['a/three'],
  )
  assert.deepEqual(
    filterStarReposBySubGroup(repos, 'official').map(r => r.name),
    ['a/one'],
  )
  assert.deepEqual(
    filterStarReposBySearch(repos, 'helpers').map(r => r.name),
    ['a/two'],
  )

  const items = [
    { name: 's1', repoUrl: 'https://github.com/a/one' },
    { name: 's2', repoUrl: 'https://github.com/a/two' },
  ]
  assert.deepEqual(
    filterStarItemsByVisibleRepos(items, [repos[0]], true).map(i => i.name),
    ['s1'],
  )
  assert.equal(filterStarItemsByVisibleRepos(items, [repos[0]], false).length, 2)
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

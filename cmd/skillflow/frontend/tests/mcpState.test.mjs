import test from 'node:test'
import assert from 'node:assert/strict'
import {
  canStartMCPBatchPush,
  filterAndSortMCPServers,
  formatMCPMissingSecretKeys,
  selectAllReadyVisibleServers,
  toggleBatchReadyServer,
} from '../.tmp-tests/src/lib/mcpState.js'

test('toggleBatchReadyServer blocks selecting servers missing local secrets', () => {
  const unready = { name: 'github', readyToPush: false }
  const ready = { name: 'fetch', readyToPush: true }

  assert.deepEqual(toggleBatchReadyServer([], unready), [])
  assert.deepEqual(toggleBatchReadyServer([], ready), ['fetch'])
  assert.deepEqual(toggleBatchReadyServer(['fetch'], ready), [])
})

test('selectAllReadyVisibleServers only picks servers whose secrets are configured', () => {
  const list = [
    { name: 'github', readyToPush: false },
    { name: 'fetch', readyToPush: true },
    { name: 'docs', readyToPush: true },
  ]
  assert.deepEqual(selectAllReadyVisibleServers(list), ['fetch', 'docs'])
})

test('canStartMCPBatchPush requires ready servers and target agents', () => {
  const map = new Map([
    ['github', { readyToPush: false }],
    ['fetch', { readyToPush: true }],
  ])
  assert.equal(canStartMCPBatchPush(['fetch'], [], map), false)
  assert.equal(canStartMCPBatchPush(['github'], ['codex'], map), false)
  assert.equal(canStartMCPBatchPush(['fetch'], ['codex'], map), true)
})

test('filterAndSortMCPServers filters by name/command/url and sorts', () => {
  const items = [
    { name: 'zeta', enabled: true, transport: 'stdio', command: 'npx', args: ['mcp-zeta'], readyToPush: true },
    { name: 'alpha', enabled: true, transport: 'http', url: 'https://docs.example.com/mcp', readyToPush: true },
  ]
  assert.deepEqual(
    filterAndSortMCPServers(items, '', 'asc').map(i => i.name),
    ['alpha', 'zeta'],
  )
  assert.deepEqual(
    filterAndSortMCPServers(items, 'example.com', 'asc').map(i => i.name),
    ['alpha'],
  )
  assert.equal(
    formatMCPMissingSecretKeys([{ serverName: 'github', kind: 'env', key: 'GITHUB_PAT' }]),
    'GITHUB_PAT',
  )
})

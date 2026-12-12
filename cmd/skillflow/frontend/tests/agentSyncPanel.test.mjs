import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  collapseAgentSyncPanelOnScroll,
  createAgentSyncPanelState,
  syncAgentSyncPanelForBatchMode,
  toggleAgentSyncPanel,
} from '../.tmp-tests/src/lib/agentSyncPanelState.js'

const memorySource = readFileSync(new URL('../src/pages/Memory.tsx', import.meta.url), 'utf8')
const mcpSource = readFileSync(new URL('../src/pages/MCP.tsx', import.meta.url), 'utf8')

test('agent sync panel starts collapsed by default', () => {
  assert.deepEqual(createAgentSyncPanelState(), {
    expanded: false,
    normalExpanded: false,
  })
})

test('toggleAgentSyncPanel toggles expanded and tracks normal-mode preference', () => {
  const initial = createAgentSyncPanelState()
  const opened = toggleAgentSyncPanel(initial, false)
  assert.deepEqual(opened, { expanded: true, normalExpanded: true })

  const collapsedInBatch = toggleAgentSyncPanel(opened, true)
  assert.deepEqual(collapsedInBatch, { expanded: false, normalExpanded: true })

  const closedNormal = toggleAgentSyncPanel(opened, false)
  assert.deepEqual(closedNormal, { expanded: false, normalExpanded: false })
})

test('syncAgentSyncPanelForBatchMode auto-expands on batch entry and restores on exit', () => {
  const collapsed = createAgentSyncPanelState()
  const inBatch = syncAgentSyncPanelForBatchMode(collapsed, true)
  assert.deepEqual(inBatch, { expanded: true, normalExpanded: false })

  const afterBatch = syncAgentSyncPanelForBatchMode(inBatch, false)
  assert.deepEqual(afterBatch, { expanded: false, normalExpanded: false })

  const keptOpen = { expanded: true, normalExpanded: true }
  const afterBatchKeptOpen = syncAgentSyncPanelForBatchMode(keptOpen, false)
  assert.deepEqual(afterBatchKeptOpen, { expanded: true, normalExpanded: true })
})

test('collapseAgentSyncPanelOnScroll auto-collapses expanded normal panel on scroll', () => {
  const expanded = { expanded: true, normalExpanded: true }

  assert.equal(collapseAgentSyncPanelOnScroll(expanded, false, 10), expanded)
  assert.equal(collapseAgentSyncPanelOnScroll(expanded, true, 100), expanded)

  const collapsed = collapseAgentSyncPanelOnScroll(expanded, false, 40)
  assert.deepEqual(collapsed, { expanded: false, normalExpanded: false })
})

test('Memory and MCP pages both use AgentSyncPanel with one-agent-per-row layout and scroll auto-collapse', () => {
  for (const [name, source] of [['Memory.tsx', memorySource], ['MCP.tsx', mcpSource]]) {
    assert.match(source, /<AgentSyncPanel/, `${name} should use AgentSyncPanel`)
    assert.match(source, /className="flex flex-col gap-2\.5"/, `${name} should render one agent per row`)
    assert.match(source, /collapseAgentSyncPanelOnScroll/, `${name} should auto-collapse on scroll`)
    assert.match(source, /syncAgentSyncPanelForBatchMode/, `${name} should auto-expand/restore on batch mode`)
  }
})

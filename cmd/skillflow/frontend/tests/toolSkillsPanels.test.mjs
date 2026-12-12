import test from 'node:test'
import assert from 'node:assert/strict'
import {
  filterAndSortSubagentEntries,
  getDefaultToolSkillsPanel,
} from '../.tmp-tests/src/lib/toolSkillsPanels.js'

test('getDefaultToolSkillsPanel returns skills', () => {
  assert.equal(getDefaultToolSkillsPanel(), 'skills')
})

test('filterAndSortSubagentEntries filters by name, displayName, description and sorts', () => {
  const items = [
    { name: 'z-reviewer', displayName: 'Zeta Reviewer', description: 'Checks code quality' },
    { name: 'a-architect', displayName: 'Alpha Architect', description: 'Designs systems' },
  ]

  assert.deepEqual(
    filterAndSortSubagentEntries(items, '', 'asc').map(item => item.name),
    ['a-architect', 'z-reviewer'],
  )
  assert.deepEqual(
    filterAndSortSubagentEntries(items, '', 'desc').map(item => item.name),
    ['z-reviewer', 'a-architect'],
  )
  assert.deepEqual(
    filterAndSortSubagentEntries(items, 'quality', 'asc').map(item => item.name),
    ['z-reviewer'],
  )
})

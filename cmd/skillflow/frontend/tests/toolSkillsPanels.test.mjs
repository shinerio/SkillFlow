import test from 'node:test'
import assert from 'node:assert/strict'
import { getDefaultToolSkillsPanel } from '../.tmp-tests/src/lib/toolSkillsPanels.js'

test('getDefaultToolSkillsPanel returns skills', () => {
  assert.equal(getDefaultToolSkillsPanel(), 'skills')
})

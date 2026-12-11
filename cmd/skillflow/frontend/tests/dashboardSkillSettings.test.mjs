import test from 'node:test'
import assert from 'node:assert/strict'
import {
  createToolSkillsEventSubscriptions,
  listDashboardToolbarActionKeys,
} from '../.tmp-tests/src/lib/dashboardSkillSettings.js'

test('dashboard toolbar keeps only batch delete and import after issue #104', () => {
  assert.deepEqual(listDashboardToolbarActionKeys(), [
    'batchDelete',
    'import',
  ])
})

test('tool skills event subscriptions reload on skills.updated', () => {
  const load = () => {}
  const subscriptions = createToolSkillsEventSubscriptions(load)

  assert.deepEqual(subscriptions.map(([eventName]) => eventName), [
    'skills.updated',
  ])
  assert.ok(subscriptions.every(([, handler]) => handler === load))
})

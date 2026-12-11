import test from 'node:test'
import assert from 'node:assert/strict'
import { buildSkillDetailInfo, formatSkillTimestamp } from '../.tmp-tests/src/lib/skillDetail.js'

test('buildSkillDetailInfo reads the ListSkills entry fields', () => {
  const info = buildSkillDetailInfo({
    id: 's1',
    name: 'demo',
    category: 'Tools',
    source: 'github',
    installedAt: '2026-12-11T10:00:00Z',
    lastUpdateError: 'network down',
    lastUpdateErrorAt: '2026-12-11T11:00:00Z',
  })
  assert.equal(info.name, 'demo')
  assert.equal(info.category, 'Tools')
  assert.equal(info.source, 'github')
  assert.equal(info.installedAt, '2026-12-11T10:00:00Z')
  assert.equal(info.lastUpdateError, 'network down')
  assert.equal(info.lastUpdateErrorAt, '2026-12-11T11:00:00Z')
})

test('buildSkillDetailInfo surfaces repository fields when the backend provides them', () => {
  const info = buildSkillDetailInfo({
    name: 'demo',
    source: 'github',
    sourceUrl: 'https://github.com/owner/repo',
    sourceSubPath: 'skills/demo',
  })
  assert.equal(info.sourceUrl, 'https://github.com/owner/repo')
  assert.equal(info.sourceSubPath, 'skills/demo')
})

test('buildSkillDetailInfo defaults missing fields safely', () => {
  const info = buildSkillDetailInfo(null)
  assert.equal(info.name, '')
  assert.equal(info.category, '')
  assert.equal(info.source, 'manual')
  assert.equal(info.sourceUrl, null)
  assert.equal(info.sourceSubPath, null)
  assert.equal(info.installedAt, null)
  assert.equal(info.lastUpdateError, null)
})

test('formatSkillTimestamp hides the Go zero time and invalid values', () => {
  assert.equal(formatSkillTimestamp('0001-01-01T00:00:00Z', 'en-US'), null)
  assert.equal(formatSkillTimestamp('', 'en-US'), null)
  assert.equal(formatSkillTimestamp(undefined, 'en-US'), null)
  assert.equal(formatSkillTimestamp('not a date', 'en-US'), null)
})

test('formatSkillTimestamp formats real timestamps for the active locale', () => {
  const formatted = formatSkillTimestamp('2026-12-11T10:00:00Z', 'en-US')
  assert.ok(typeof formatted === 'string' && formatted.includes('2026'))
})

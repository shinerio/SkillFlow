import test from 'node:test'
import assert from 'node:assert/strict'
import {
  createSkillUpdateAggregator,
  createUpdateFailureDeduper,
  parseSkillUpdatedPayload,
  parseSkillUpdateFailedPayload,
} from '../.tmp-tests/src/lib/skillUpdateNotice.js'

// Minimal fake clock so debounce behavior is deterministic in node tests.
function createFakeClock() {
  let now = 0
  let nextId = 1
  const timers = new Map()
  return {
    setTimer(callback, delay) {
      const id = nextId++
      timers.set(id, { at: now + delay, callback })
      return id
    },
    clearTimer(id) {
      timers.delete(id)
    },
    advance(ms) {
      const target = now + ms
      for (;;) {
        let earliest = null
        for (const [id, timer] of timers) {
          if (timer.at <= target && (earliest === null || timer.at < earliest.at)) {
            earliest = { id, ...timer }
          }
        }
        if (!earliest) break
        now = earliest.at
        timers.delete(earliest.id)
        earliest.callback()
      }
      now = target
    },
    pendingCount() {
      return timers.size
    },
  }
}

test('parseSkillUpdatedPayload accepts JSON strings and objects', () => {
  const payload = { skillId: 's1', skillName: 'demo', trigger: 'startup', localEditsBackedUp: true }
  assert.deepEqual(parseSkillUpdatedPayload(JSON.stringify(payload)), payload)
  assert.deepEqual(parseSkillUpdatedPayload(payload), payload)
})

test('parseSkillUpdatedPayload defaults optional fields and rejects invalid input', () => {
  assert.deepEqual(parseSkillUpdatedPayload({ skillId: 's1' }), {
    skillId: 's1', skillName: '', trigger: '', localEditsBackedUp: false,
  })
  assert.equal(parseSkillUpdatedPayload(null), null)
  assert.equal(parseSkillUpdatedPayload('not json'), null)
  assert.equal(parseSkillUpdatedPayload({ skillName: 'no id' }), null)
  assert.equal(parseSkillUpdatedPayload([]), null)
})

test('parseSkillUpdateFailedPayload reads reason and trigger', () => {
  assert.deepEqual(parseSkillUpdateFailedPayload(JSON.stringify({
    skillId: 's1', skillName: 'demo', reason: 'network down', trigger: 'ticker',
  })), { skillId: 's1', skillName: 'demo', reason: 'network down', trigger: 'ticker' })
  assert.equal(parseSkillUpdateFailedPayload({ reason: 'no id' }), null)
})

test('aggregator debounces a burst into one flush with per-skill dedupe', () => {
  const clock = createFakeClock()
  const flushes = []
  const aggregator = createSkillUpdateAggregator({
    onFlush: summary => flushes.push(summary),
    delayMs: 800,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  })

  aggregator.push({ skillId: 's1', skillName: 'a', trigger: 'startup', localEditsBackedUp: false })
  clock.advance(300)
  aggregator.push({ skillId: 's2', skillName: 'b', trigger: 'startup', localEditsBackedUp: true })
  clock.advance(300)
  aggregator.push({ skillId: 's1', skillName: 'a', trigger: 'startup', localEditsBackedUp: false })
  assert.equal(flushes.length, 0)

  clock.advance(800)
  assert.equal(flushes.length, 1)
  assert.deepEqual(flushes[0], { count: 2, backedUpCount: 1, skillIds: ['s1', 's2'] })
  assert.equal(clock.pendingCount(), 0)
})

test('aggregator keeps localEditsBackedUp when any event for the skill reports it', () => {
  const clock = createFakeClock()
  const flushes = []
  const aggregator = createSkillUpdateAggregator({
    onFlush: summary => flushes.push(summary),
    delayMs: 100,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  })
  aggregator.push({ skillId: 's1', skillName: 'a', trigger: 't', localEditsBackedUp: true })
  aggregator.push({ skillId: 's1', skillName: 'a', trigger: 't', localEditsBackedUp: false })
  clock.advance(100)
  assert.deepEqual(flushes[0], { count: 1, backedUpCount: 1, skillIds: ['s1'] })
})

test('aggregator flush and dispose cancel pending timers', () => {
  const clock = createFakeClock()
  const flushes = []
  const aggregator = createSkillUpdateAggregator({
    onFlush: summary => flushes.push(summary),
    delayMs: 100,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  })
  aggregator.push({ skillId: 's1', skillName: 'a', trigger: 't', localEditsBackedUp: false })
  aggregator.flush()
  assert.equal(flushes.length, 1)
  clock.advance(500)
  assert.equal(flushes.length, 1)

  aggregator.push({ skillId: 's2', skillName: 'b', trigger: 't', localEditsBackedUp: false })
  aggregator.dispose()
  clock.advance(500)
  assert.equal(flushes.length, 1)
  aggregator.flush()
  assert.equal(flushes.length, 1)
})

test('failure deduper notifies once per skill+reason until the skill succeeds', () => {
  const deduper = createUpdateFailureDeduper()
  assert.equal(deduper.shouldNotify('s1', 'network down'), true)
  assert.equal(deduper.shouldNotify('s1', 'network down'), false)
  assert.equal(deduper.shouldNotify('s1', 'disk full'), true)
  assert.equal(deduper.shouldNotify('s2', 'network down'), true)

  deduper.clearSkill('s1')
  assert.equal(deduper.shouldNotify('s1', 'network down'), true)
  assert.equal(deduper.shouldNotify('s2', 'network down'), false)
})

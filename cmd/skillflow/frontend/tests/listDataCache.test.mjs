import test from 'node:test'
import assert from 'node:assert/strict'
import {
  readListCache,
  writeListCache,
  clearListCache,
  loadListData,
} from '../.tmp-tests/src/lib/listDataCache.js'

test('list cache returns undefined for unknown keys and stores payloads', () => {
  clearListCache()
  assert.equal(readListCache('missing'), undefined)
  writeListCache('skills', [{ id: 'a' }])
  assert.deepEqual(readListCache('skills'), [{ id: 'a' }])
})

test('loadListData caches successful fetches for instant remounts', async () => {
  clearListCache()
  const { data, stale } = await loadListData('dashboard', async () => ({ skills: ['a'] }))
  assert.equal(stale, false)
  assert.deepEqual(data, { skills: ['a'] })
  assert.deepEqual(readListCache('dashboard'), { skills: ['a'] })
})

test('loadListData marks older in-flight results stale when a newer load started', async () => {
  clearListCache()
  let resolveSlow
  const slow = loadListData('key', () => new Promise(resolve => { resolveSlow = resolve }))
  const fast = await loadListData('key', async () => 'fresh')
  assert.equal(fast.stale, false)
  assert.equal(fast.data, 'fresh')

  resolveSlow('outdated')
  const slowResult = await slow
  assert.equal(slowResult.stale, true)
  // The stale result must not overwrite the newer cached payload.
  assert.equal(readListCache('key'), 'fresh')
})

test('loadListData leaves the previous cache intact when the fetch fails', async () => {
  clearListCache()
  writeListCache('key', 'last-good')
  await assert.rejects(
    () => loadListData('key', async () => { throw new Error('boom') }),
    /boom/,
  )
  assert.equal(readListCache('key'), 'last-good')
})

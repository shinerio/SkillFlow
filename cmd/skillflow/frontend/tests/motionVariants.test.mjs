import test from 'node:test'
import assert from 'node:assert/strict'
import { PRECISION_EASE, pageVariants } from '../.tmp-tests/src/lib/motionVariants.js'

test('pageVariants uses precision micro-motion transitions for route changes', () => {
  assert.deepEqual(pageVariants.initial, { opacity: 0, y: 4 })
  assert.deepEqual(pageVariants.animate, {
    opacity: 1,
    y: 0,
    transition: { duration: 0.16, ease: PRECISION_EASE },
  })
  assert.deepEqual(pageVariants.exit, {
    opacity: 0,
    transition: { duration: 0.08, ease: 'easeOut' },
  })
})

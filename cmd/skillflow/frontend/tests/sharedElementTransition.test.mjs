import test from 'node:test'
import assert from 'node:assert/strict'
import {
  SHARED_ELEMENT_DURATION_MS,
  SHARED_ELEMENT_EASING,
  computeMorphFrame,
  identityFrame,
} from '../.tmp-tests/src/lib/sharedElementTransition.js'

// Applies a `translate(dx, dy) scale(sx, sy)` frame (centre origin) to a rect
// the same way the browser does, to verify the mapping lands on the source.
function applyFrame(target, frame) {
  const transform = /translate\(([-\d.]+)px, ([-\d.]+)px\) scale\(([-\d.]+), ([-\d.]+)\)/.exec(frame.transform)
  assert.ok(transform, `transform must be translate+scale, got: ${frame.transform}`)
  const [, dx, dy, sx, sy] = transform.map(Number)
  const cx = target.left + target.width / 2
  const cy = target.top + target.height / 2
  return {
    left: cx + dx - (target.width * sx) / 2,
    top: cy + dy - (target.height * sy) / 2,
    width: target.width * sx,
    height: target.height * sy,
    scaleX: sx,
    scaleY: sy,
  }
}

function parseRadius(borderRadius) {
  const [rx, ry = rx] = borderRadius.split('/').map(part => parseFloat(part))
  return { rx, ry }
}

test('transition lasts 400ms with a shared easing curve', () => {
  assert.equal(SHARED_ELEMENT_DURATION_MS, 400)
  assert.match(SHARED_ELEMENT_EASING, /^cubic-bezier\(/)
})

test('morph frame maps the pane exactly onto the card rect', () => {
  const card = { left: 40, top: 220, width: 280, height: 118 }
  const pane = { left: 360, top: 90, width: 560, height: 620 }
  const frame = computeMorphFrame(card, 12, pane)
  assert.ok(frame)
  const mapped = applyFrame(pane, frame)
  assert.ok(Math.abs(mapped.left - card.left) < 1e-9)
  assert.ok(Math.abs(mapped.top - card.top) < 1e-9)
  assert.ok(Math.abs(mapped.width - card.width) < 1e-9)
  assert.ok(Math.abs(mapped.height - card.height) < 1e-9)
})

test('border radius is pre-divided by scale so the rendered corner matches the card', () => {
  const card = { left: 40, top: 220, width: 280, height: 118 }
  const pane = { left: 360, top: 90, width: 560, height: 620 }
  const frame = computeMorphFrame(card, 12, pane)
  assert.ok(frame)
  const { scaleX, scaleY } = applyFrame(pane, frame)
  const { rx, ry } = parseRadius(frame.borderRadius)
  assert.ok(Math.abs(rx * scaleX - 12) < 1e-9)
  assert.ok(Math.abs(ry * scaleY - 12) < 1e-9)
})

test('identical rects produce an identity mapping', () => {
  const rect = { left: 100, top: 100, width: 300, height: 200 }
  const frame = computeMorphFrame(rect, 12, rect)
  assert.ok(frame)
  const mapped = applyFrame(rect, frame)
  assert.equal(mapped.left, rect.left)
  assert.equal(mapped.top, rect.top)
  assert.equal(mapped.width, rect.width)
  assert.equal(mapped.height, rect.height)
  assert.deepEqual(parseRadius(frame.borderRadius), { rx: 12, ry: 12 })
})

test('degenerate rects return null so callers fall back to a fade', () => {
  const rect = { left: 0, top: 0, width: 300, height: 200 }
  assert.equal(computeMorphFrame({ ...rect, width: 0 }, 12, rect), null)
  assert.equal(computeMorphFrame({ ...rect, height: 0 }, 12, rect), null)
  assert.equal(computeMorphFrame(rect, 12, { ...rect, width: 0 }), null)
  assert.equal(computeMorphFrame(rect, 12, { ...rect, height: 0 }), null)
})

test('negative radius is clamped to zero', () => {
  const rect = { left: 0, top: 0, width: 300, height: 200 }
  const frame = computeMorphFrame(rect, -5, rect)
  assert.ok(frame)
  assert.deepEqual(parseRadius(frame.borderRadius), { rx: 0, ry: 0 })
})

test('identity frame restores the pane radius and no transform offset', () => {
  const frame = identityFrame(38)
  assert.equal(frame.transform, 'translate(0px, 0px) scale(1, 1)')
  assert.deepEqual(parseRadius(frame.borderRadius), { rx: 38, ry: 38 })
})

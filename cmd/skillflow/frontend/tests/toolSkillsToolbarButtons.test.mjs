import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('../src/pages/ToolSkills.tsx', import.meta.url), 'utf8')

test('tool skills toolbar actions are glass buttons on one shared row height', () => {
  // The legacy plain-button classes are gone; toolbar actions are kit GlassButtons.
  assert.doesNotMatch(source, /(?<!--)btn-secondary/)
  assert.doesNotMatch(source, /(?<!--)btn-primary/)
  const glassUsages = source.match(/<GlassButton[\s>]/g) ?? []
  assert.ok(glassUsages.length >= 3, 'expected manage, manual pull, and batch delete to be GlassButtons')

  // One height per row: the pull-mode toolbar holds a GlassSelect, so its row is lg.
  assert.match(source, /const toolbarControlSize = showingPullMode \? 'lg' : 'md'/)
  assert.match(source, /<GlassSelect/)
})
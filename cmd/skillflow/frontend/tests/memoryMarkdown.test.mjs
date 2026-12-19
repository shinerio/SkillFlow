import test from 'node:test'
import assert from 'node:assert/strict'
import { renderMemoryMarkdown, stripMarkdownToPlainText } from '../.tmp-tests/src/lib/memoryMarkdown.js'

test('renderMemoryMarkdown renders common markdown blocks and inline syntax', () => {
  const html = renderMemoryMarkdown(`# Title

Paragraph with **bold**, *italic*, ~~strike~~, [link](https://example.com) and \`inline\`.

---

> Quote line

- First
- Second

\`\`\`
const answer = 42
\`\`\`
`)

  assert.match(html, /<h1>Title<\/h1>/)
  assert.match(html, /<strong>bold<\/strong>/)
  assert.match(html, /<em>italic<\/em>/)
  assert.match(html, /<del>strike<\/del>/)
  assert.match(html, /<p>Paragraph with .*<a href="https:\/\/example.com"/)
  assert.match(html, /<code>inline<\/code>/)
  assert.match(html, /<hr \/>/)
  assert.match(html, /<blockquote><p>Quote line<\/p><\/blockquote>/)
  assert.match(html, /<ul><li>First<\/li><li>Second<\/li><\/ul>/)
  assert.match(html, /<pre><code>const answer = 42<\/code><\/pre>/)
})

test('renderMemoryMarkdown escapes html and blocks unsafe link schemes', () => {
  const html = renderMemoryMarkdown('<script>alert(1)</script> [click](javascript:alert(1))')

  assert.doesNotMatch(html, /<script>/)
  assert.match(html, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/)
  assert.doesNotMatch(html, /javascript:/)
})

test('stripMarkdownToPlainText produces clean single-line summary text', () => {
  const summary = stripMarkdownToPlainText('# Heading\n\n**Great** [repo](https://example.com) with `cli`.\n- Point 1')
  assert.equal(summary, 'Heading Great repo with cli. Point 1')
})

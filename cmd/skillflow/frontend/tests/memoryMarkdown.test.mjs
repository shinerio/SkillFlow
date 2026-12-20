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
  const html = renderMemoryMarkdown(
    '<script>alert(1)</script> [click](javascript:alert(1)) [relative](/docs/guide.md) [ok](https://example.com) [mail](mailto:test@example.com) [anchor](#section)',
  )

  assert.doesNotMatch(html, /<script>/)
  assert.match(html, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/)
  assert.doesNotMatch(html, /javascript:/)
  assert.doesNotMatch(html, /href="\/docs\/guide\.md"/)
  assert.match(html, /relative/)
  assert.match(html, /<a href="https:\/\/example\.com"/)
  assert.match(html, /<a href="mailto:test@example\.com"/)
  assert.match(html, /<a href="#section"/)
})

test('renderMemoryMarkdown keeps standalone skillflow managed markers separated from adjacent blocks', () => {
  const html = renderMemoryMarkdown(`User note
<skillflow-managed>
# Managed Title
- First rule
- Second rule
</skillflow-managed>
  <skillflow-module>  
- @rules/sf-testing.md
  </skillflow-module>  
Tail paragraph`)

  assert.equal(
    html,
    [
      '<p>User note</p>',
      '<p>&lt;skillflow-managed&gt;</p>',
      '<h1>Managed Title</h1>',
      '<ul><li>First rule</li><li>Second rule</li></ul>',
      '<p>&lt;/skillflow-managed&gt;</p>',
      '<p>&lt;skillflow-module&gt;</p>',
      '<ul><li>@rules/sf-testing.md</li></ul>',
      '<p>&lt;/skillflow-module&gt;</p>',
      '<p>Tail paragraph</p>',
    ].join(''),
  )
})

test('stripMarkdownToPlainText produces clean single-line summary text', () => {
  const summary = stripMarkdownToPlainText('# Heading\n\n**Great** [repo](https://example.com) with `cli`.\n- Point 1')
  assert.equal(summary, 'Heading Great repo with cli. Point 1')
})

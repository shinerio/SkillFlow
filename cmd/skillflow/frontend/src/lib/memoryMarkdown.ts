function escapeHtml(value: string): string {
  return value
    .split('&').join('&amp;')
    .split('<').join('&lt;')
    .split('>').join('&gt;')
    .split('"').join('&quot;')
    .split("'").join('&#39;')
}

function isSafeLinkUrl(url: string): boolean {
  const trimmed = url.trim().toLowerCase()
  if (!trimmed) return false
  return (
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('mailto:') ||
    trimmed.startsWith('#')
  )
}

const SKILLFLOW_MARKER_LINE_RE = /^\s*<\/?skillflow-(?:managed|module)>\s*$/

function formatInlineMarkdown(text: string): string {
  let result = ''
  let index = 0

  while (index < text.length) {
    if (text[index] === '`') {
      const codeEnd = text.indexOf('`', index + 1)
      if (codeEnd > index + 1) {
        result += `<code>${escapeHtml(text.slice(index + 1, codeEnd))}</code>`
        index = codeEnd + 1
        continue
      }
    }

    if (text.startsWith('**', index)) {
      const boldEnd = text.indexOf('**', index + 2)
      if (boldEnd > index + 2) {
        result += `<strong>${formatInlineMarkdown(text.slice(index + 2, boldEnd))}</strong>`
        index = boldEnd + 2
        continue
      }
    }

    if (text.startsWith('~~', index)) {
      const strikeEnd = text.indexOf('~~', index + 2)
      if (strikeEnd > index + 2) {
        result += `<del>${formatInlineMarkdown(text.slice(index + 2, strikeEnd))}</del>`
        index = strikeEnd + 2
        continue
      }
    }

    if (text[index] === '*' && text[index + 1] !== '*') {
      const italicEnd = text.indexOf('*', index + 1)
      if (italicEnd > index + 1) {
        result += `<em>${formatInlineMarkdown(text.slice(index + 1, italicEnd))}</em>`
        index = italicEnd + 1
        continue
      }
    }

    if (text[index] === '[') {
      const textEnd = text.indexOf(']', index + 1)
      const urlStart = textEnd >= 0 ? text.indexOf('(', textEnd + 1) : -1
      const urlEnd = urlStart >= 0 ? text.indexOf(')', urlStart + 1) : -1
      if (textEnd > index + 1 && urlStart === textEnd + 1 && urlEnd > urlStart + 1) {
        const label = text.slice(index + 1, textEnd)
        const url = text.slice(urlStart + 1, urlEnd)
        if (isSafeLinkUrl(url)) {
          result += `<a href="${escapeHtml(url)}" target="_blank" rel="noreferrer">${escapeHtml(label)}</a>`
        } else {
          result += escapeHtml(label)
        }
        index = urlEnd + 1
        continue
      }
    }

    result += escapeHtml(text[index])
    index++
  }

  return result
}

export function stripMarkdownToPlainText(markdown: string): string {
  if (!markdown) return ''
  return markdown
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/^\s{0,3}#{1,6}\s+/gm, '')
    .replace(/^\s{0,3}>\s?/gm, '')
    .replace(/^\s{0,3}[-*+]\s+/gm, '')
    .replace(/^\s{0,3}\d+\.\s+/gm, '')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/~~([^~]+)~~/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/\s+/g, ' ')
    .trim()
}

function renderParagraph(lines: string[]): string {
  return `<p>${formatInlineMarkdown(lines.join(' '))}</p>`
}

function renderList(items: string[], ordered: boolean): string {
  const tag = ordered ? 'ol' : 'ul'
  return `<${tag}>${items.map(item => `<li>${formatInlineMarkdown(item)}</li>`).join('')}</${tag}>`
}

export function renderMemoryMarkdown(markdown: string): string {
  const lines = markdown.split('\r\n').join('\n').split('\n')
  const html: string[] = []
  let paragraphLines: string[] = []
  let listItems: string[] = []
  let listOrdered = false
  let quoteLines: string[] = []
  let codeLines: string[] = []
  let inCodeFence = false

  const flushParagraph = () => {
    if (paragraphLines.length === 0) return
    html.push(renderParagraph(paragraphLines))
    paragraphLines = []
  }

  const flushList = () => {
    if (listItems.length === 0) return
    html.push(renderList(listItems, listOrdered))
    listItems = []
  }

  const flushQuote = () => {
    if (quoteLines.length === 0) return
    html.push(`<blockquote>${renderParagraph(quoteLines)}</blockquote>`)
    quoteLines = []
  }

  const flushCode = () => {
    if (!inCodeFence) return
    html.push(`<pre><code>${escapeHtml(codeLines.join('\n'))}</code></pre>`)
    codeLines = []
    inCodeFence = false
  }

  for (const line of lines) {
    if (line.startsWith('```')) {
      flushParagraph()
      flushList()
      flushQuote()
      if (inCodeFence) {
        flushCode()
      } else {
        inCodeFence = true
        codeLines = []
      }
      continue
    }

    if (inCodeFence) {
      codeLines.push(line)
      continue
    }

    if (!line.trim()) {
      flushParagraph()
      flushList()
      flushQuote()
      continue
    }

    if (SKILLFLOW_MARKER_LINE_RE.test(line)) {
      flushParagraph()
      flushList()
      flushQuote()
      html.push(`<p>${escapeHtml(line.trim())}</p>`)
      continue
    }

    if (/^\s*([-*_])\1{2,}\s*$/.test(line)) {
      flushParagraph()
      flushList()
      flushQuote()
      html.push('<hr />')
      continue
    }

    const headingMatch = line.match(/^(#{1,6})\s+(.*)$/)
    if (headingMatch) {
      flushParagraph()
      flushList()
      flushQuote()
      const level = headingMatch[1].length
      html.push(`<h${level}>${formatInlineMarkdown(headingMatch[2])}</h${level}>`)
      continue
    }

    const quoteMatch = line.match(/^>\s?(.*)$/)
    if (quoteMatch) {
      flushParagraph()
      flushList()
      quoteLines.push(quoteMatch[1])
      continue
    }

    const orderedMatch = line.match(/^\d+\.\s+(.*)$/)
    if (orderedMatch) {
      flushParagraph()
      flushQuote()
      if (listItems.length > 0 && !listOrdered) {
        flushList()
      }
      listOrdered = true
      listItems.push(orderedMatch[1])
      continue
    }

    const unorderedMatch = line.match(/^[-*+]\s+(.*)$/)
    if (unorderedMatch) {
      flushParagraph()
      flushQuote()
      if (listItems.length > 0 && listOrdered) {
        flushList()
      }
      listOrdered = false
      listItems.push(unorderedMatch[1])
      continue
    }

    flushList()
    flushQuote()
    paragraphLines.push(line.trim())
  }

  flushParagraph()
  flushList()
  flushQuote()
  if (inCodeFence) {
    flushCode()
  }

  return html.join('')
}

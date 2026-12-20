import { useMemo, type MouseEvent, type ReactNode } from 'react'
import { renderMemoryMarkdown } from '../lib/memoryMarkdown'
import { shell } from '../lib/shell'

interface MarkdownPreviewProps {
  content: string
  empty?: ReactNode
  compact?: boolean
  className?: string
}

const EXTERNAL_URL_RE = /^(https?:\/\/|mailto:)/i

export default function MarkdownPreview({ content, empty = null, compact = false, className }: MarkdownPreviewProps) {
  const html = useMemo(() => (content.trim() ? renderMemoryMarkdown(content) : ''), [content])

  if (!html) return <>{empty}</>

  const handleClick = (event: MouseEvent<HTMLDivElement>) => {
    const anchor = event.target instanceof Element ? event.target.closest('a[href]') : null
    if (!anchor) return
    event.preventDefault()
    const href = anchor.getAttribute('href')?.trim() ?? ''
    if (EXTERNAL_URL_RE.test(href)) void shell.OpenURL(href)
  }

  const classes = [
    'memory-markdown-preview',
    compact ? 'memory-markdown-preview--compact' : '',
    className ?? '',
  ].filter(Boolean).join(' ')

  return <div className={classes} onClick={handleClick} dangerouslySetInnerHTML={{ __html: html }} />
}

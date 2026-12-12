export type ToolSkillsPanel = 'skills' | 'memory' | 'mcp' | 'subagents'
type ToolSkillsSortOrder = 'asc' | 'desc'

export type McpEntryLike = {
  name: string
  transport?: string
  command?: string
  args?: string[]
  url?: string
  managed?: boolean
}

export type SubagentEntryLike = {
  name: string
  displayName?: string
  description?: string
  filePath?: string
}

const nameCollator = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
})

export function getDefaultToolSkillsPanel(): ToolSkillsPanel {
  return 'skills'
}

export function filterAndSortMcpEntries<TMcp extends McpEntryLike>(
  items: TMcp[],
  search: string,
  sortOrder: ToolSkillsSortOrder,
): TMcp[] {
  const query = search.trim().toLowerCase()
  const filtered = query
    ? items.filter(item =>
        item.name.toLowerCase().includes(query) ||
        (item.command ?? '').toLowerCase().includes(query) ||
        (item.url ?? '').toLowerCase().includes(query) ||
        (item.args ?? []).some(arg => arg.toLowerCase().includes(query)),
      )
    : items

  return [...filtered].sort((left, right) => {
    const result = nameCollator.compare(left.name.trim(), right.name.trim())
    return sortOrder === 'asc' ? result : -result
  })
}

export function filterAndSortSubagentEntries<TSubagent extends SubagentEntryLike>(
  items: TSubagent[],
  search: string,
  sortOrder: ToolSkillsSortOrder,
): TSubagent[] {
  const query = search.trim().toLowerCase()
  const filtered = query
    ? items.filter(item =>
        item.name.toLowerCase().includes(query) ||
        (item.displayName ?? '').toLowerCase().includes(query) ||
        (item.description ?? '').toLowerCase().includes(query) ||
        (item.filePath ?? '').toLowerCase().includes(query),
      )
    : items

  return [...filtered].sort((left, right) => {
    const leftLabel = (left.displayName || left.name).trim()
    const rightLabel = (right.displayName || right.name).trim()
    const result = nameCollator.compare(leftLabel, rightLabel)
    return sortOrder === 'asc' ? result : -result
  })
}

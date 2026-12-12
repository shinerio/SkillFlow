export type ToolSkillsPanel = 'skills' | 'memory' | 'mcp'
type ToolSkillsSortOrder = 'asc' | 'desc'

export type McpEntryLike = {
  name: string
  transport?: string
  command?: string
  args?: string[]
  url?: string
  managed?: boolean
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

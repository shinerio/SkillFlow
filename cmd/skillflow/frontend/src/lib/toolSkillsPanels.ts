export type ToolSkillsPanel = 'skills' | 'memory' | 'mcp'
type ToolSkillsSortOrder = 'asc' | 'desc'

type SkillLike = {
  name?: string
}

type MemoryEntryLike = {
  key: string
  kind: 'main' | 'rule'
  title: string
  path: string
  content: string
  managed: boolean
}

export type McpEntryLike = {
  name: string
  transport?: string
  command?: string
  args?: string[]
  url?: string
  managed?: boolean
}

type FilterToolSkillsPanelContentInput<TSkill extends SkillLike, TMcp extends McpEntryLike = McpEntryLike> = {
  activePanel: ToolSkillsPanel
  search: string
  sortOrder: ToolSkillsSortOrder
  pushSkills: TSkill[]
  scanOnlySkills: TSkill[]
  memoryEntries: MemoryEntryLike[]
  mcpEntries?: TMcp[]
}

type FilterToolSkillsPanelContentResult<TSkill extends SkillLike, TMcp extends McpEntryLike = McpEntryLike> = {
  filteredPushSkills: TSkill[]
  filteredScanOnlySkills: TSkill[]
  filteredMemoryEntries: MemoryEntryLike[]
  filteredMcpEntries: TMcp[]
}

type VisibleToolSkillsResultCountInput<TSkill extends SkillLike, TMcp extends McpEntryLike = McpEntryLike> = {
  activePanel: ToolSkillsPanel
  filteredPushSkills: TSkill[]
  filteredScanOnlySkills: TSkill[]
  filteredMemoryEntries: MemoryEntryLike[]
  filteredMcpEntries?: TMcp[]
}

const nameCollator = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
})

export function getDefaultToolSkillsPanel(): ToolSkillsPanel {
  return 'skills'
}

export function filterToolSkillsPanelContent<TSkill extends SkillLike, TMcp extends McpEntryLike = McpEntryLike>({
  activePanel,
  search,
  sortOrder,
  pushSkills,
  scanOnlySkills,
  memoryEntries,
  mcpEntries = [],
}: FilterToolSkillsPanelContentInput<TSkill, TMcp>): FilterToolSkillsPanelContentResult<TSkill, TMcp> {
  if (activePanel === 'memory') {
    return {
      filteredPushSkills: [],
      filteredScanOnlySkills: [],
      filteredMemoryEntries: sortMemoryEntries(
        filterMemoryEntries(memoryEntries, search),
        sortOrder,
      ),
      filteredMcpEntries: [],
    }
  }

  if (activePanel === 'mcp') {
    return {
      filteredPushSkills: [],
      filteredScanOnlySkills: [],
      filteredMemoryEntries: [],
      filteredMcpEntries: filterAndSortMcpEntries(mcpEntries, search, sortOrder),
    }
  }

  return {
    filteredPushSkills: filterSkills(pushSkills, search, sortOrder),
    filteredScanOnlySkills: filterSkills(scanOnlySkills, search, sortOrder),
    filteredMemoryEntries: [],
    filteredMcpEntries: [],
  }
}

export function getVisibleToolSkillsResultCount<TSkill extends SkillLike, TMcp extends McpEntryLike = McpEntryLike>({
  activePanel,
  filteredPushSkills,
  filteredScanOnlySkills,
  filteredMemoryEntries,
  filteredMcpEntries = [],
}: VisibleToolSkillsResultCountInput<TSkill, TMcp>): number {
  if (activePanel === 'memory') return filteredMemoryEntries.length
  if (activePanel === 'mcp') return filteredMcpEntries.length
  return filteredPushSkills.length + filteredScanOnlySkills.length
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

function filterSkills<TSkill extends SkillLike>(items: TSkill[], search: string, sortOrder: ToolSkillsSortOrder): TSkill[] {
  const query = search.trim().toLocaleLowerCase()
  const filtered = query
    ? items.filter(item => (item.name ?? '').toLocaleLowerCase().includes(query))
    : items

  return [...filtered].sort((left, right) => {
    const result = nameCollator.compare((left.name ?? '').trim(), (right.name ?? '').trim())
    return sortOrder === 'asc' ? result : -result
  })
}

function filterMemoryEntries(entries: MemoryEntryLike[], search: string): MemoryEntryLike[] {
  const query = search.trim().toLowerCase()
  if (!query) return entries

  return entries.filter(entry =>
    entry.title.toLowerCase().includes(query) ||
    entry.path.toLowerCase().includes(query) ||
    entry.content.toLowerCase().includes(query),
  )
}

function sortMemoryEntries(entries: MemoryEntryLike[], sortOrder: ToolSkillsSortOrder): MemoryEntryLike[] {
  if (sortOrder === 'asc') return entries

  const mainEntry = entries.find(entry => entry.kind === 'main')
  const ruleEntries = entries.filter(entry => entry.kind === 'rule').reverse()

  return mainEntry ? [mainEntry, ...ruleEntries] : ruleEntries
}

import type { ToolSkillsPanel } from './toolSkillsPanels'

export type ToolSkillsNavItem = {
  key: string
  label: string
}

export type AgentSkillEntryLike = {
  name: string
  pushed?: boolean
  seenInAgentScan?: boolean
}

export function buildToolSkillsNavItems(agents: Array<{ name: string }>): ToolSkillsNavItem[] {
  return agents.map(agent => ({ key: agent.name, label: agent.name }))
}

export function resolveSelectedAgentTarget(currentTarget: string, agents: Array<{ name: string }>): string {
  if (currentTarget && agents.some(agent => agent.name === currentTarget)) {
    return currentTarget
  }
  return agents[0]?.name ?? ''
}

export function resolveCurrentAgentProfile<T extends { name: string }>(
  selectedTarget: string,
  localAgents: readonly T[],
  remoteAgent: T | null,
  isRemote: boolean,
): T | null {
  if (isRemote) return remoteAgent
  return localAgents.find(agent => agent.name === selectedTarget) ?? null
}

export function splitAgentSkillEntries<TSkill extends AgentSkillEntryLike>(skills: TSkill[]) {
  return {
    pushSkills: skills.filter(skill => skill.pushed),
    scanOnlySkills: skills.filter(skill => skill.seenInAgentScan && !skill.pushed),
  }
}

export function getSettledValue<T>(result: PromiseSettledResult<T>, fallback: T): T {
  return result.status === 'fulfilled' ? result.value : fallback
}

export function getToolSkillsSearchPlaceholder(
  activePanel: ToolSkillsPanel,
  t: (
    key:
      | 'toolSkills.searchMemoryPlaceholder'
      | 'toolSkills.searchSkillsPlaceholder'
      | 'toolSkills.searchMcpPlaceholder'
      | 'toolSkills.searchSubagentsPlaceholder',
  ) => string,
): string {
  if (activePanel === 'memory') return t('toolSkills.searchMemoryPlaceholder')
  if (activePanel === 'mcp') return t('toolSkills.searchMcpPlaceholder')
  if (activePanel === 'subagents') return t('toolSkills.searchSubagentsPlaceholder')
  return t('toolSkills.searchSkillsPlaceholder')
}

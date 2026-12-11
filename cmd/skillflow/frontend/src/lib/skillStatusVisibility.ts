export type SkillStatusKey = 'imported' | 'updatable' | 'pushedAgents' | 'installedAgents'
export type SkillStatusPageKey =
  | 'mySkills'
  | 'myAgents'
  | 'starredRepos'

export type SkillStatusVisibilityConfig = Record<SkillStatusPageKey, SkillStatusKey[]>

// Issue #104: My Skills and starred cards read managed install records
// (installedAgents). The updatable pill is gone everywhere — forced updates
// apply automatically, and CheckUpdates no longer exists to feed LatestSHA.
export const DEFAULT_SKILL_STATUS_VISIBILITY: SkillStatusVisibilityConfig = {
  mySkills: ['installedAgents'],
  myAgents: ['imported', 'pushedAgents'],
  starredRepos: ['imported', 'installedAgents'],
}

export function hasSkillStatus(
  visibility: SkillStatusVisibilityConfig,
  page: SkillStatusPageKey,
  status: SkillStatusKey,
) {
  return visibility[page].includes(status)
}

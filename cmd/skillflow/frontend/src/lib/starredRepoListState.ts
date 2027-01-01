import { getListLoadState, type ListLoadState } from './listLoadState.js'

export type StarredRepoListState = ListLoadState
export type BuiltinStarRepoKind = 'skill' | 'subagent' | 'mcp' | 'hook'
export type StarRepoKind = BuiltinStarRepoKind | (string & {})

export const UNCATEGORIZED_SUBGROUP = '__uncategorized__'

const customGroupIDPattern = /^[a-zA-Z0-9_-]+$/

export function isBuiltinStarRepoKind(kind?: string | null): kind is BuiltinStarRepoKind {
  const normalized = (kind ?? '').trim().toLowerCase()
  return normalized === 'skill' || normalized === 'subagent' || normalized === 'mcp' || normalized === 'hook'
}

export function normalizeStarRepoKind(raw?: string | null): StarRepoKind {
  const trimmed = (raw ?? '').trim()
  if (!trimmed) return 'skill'
  const lower = trimmed.toLowerCase()
  if (lower === 'skill' || lower === 'subagent' || lower === 'mcp' || lower === 'hook') {
    return lower
  }
  if (lower !== 'all' && customGroupIDPattern.test(trimmed)) {
    return trimmed
  }
  return 'skill'
}

export function resolveStarredRouteParams(params: {
  kind?: string
  repoEncoded?: string
}): { kind: StarRepoKind; currentRepo: string | null } {
  const { kind, repoEncoded } = params
  if (repoEncoded) {
    return {
      kind: normalizeStarRepoKind(kind),
      currentRepo: decodeURIComponent(repoEncoded),
    }
  }
  if (!kind) {
    return { kind: 'skill', currentRepo: null }
  }
  const decoded = decodeURIComponent(kind).trim()
  const lower = decoded.toLowerCase()
  if (lower === 'skill' || lower === 'subagent' || lower === 'mcp' || lower === 'hook') {
    return { kind: lower, currentRepo: null }
  }
  if (lower !== 'all' && customGroupIDPattern.test(decoded)) {
    return { kind: decoded, currentRepo: null }
  }
  // Legacy /starred/:repoEncoded route compatibility
  return { kind: 'skill', currentRepo: decoded }
}

export function buildStarredRepoPath(kind: StarRepoKind, repoURL?: string | null): string {
  const normalized = normalizeStarRepoKind(kind)
  if (!repoURL) {
    return normalized === 'skill' ? '/starred' : `/starred/${encodeURIComponent(normalized)}`
  }
  return `/starred/${encodeURIComponent(normalized)}/${encodeURIComponent(repoURL)}`
}

export function countStarReposBySubGroup(repos: { subGroup?: string }[]): {
  total: number
  uncategorized: number
  bySubGroup: Record<string, number>
} {
  const bySubGroup: Record<string, number> = {}
  let uncategorized = 0
  for (const repo of repos) {
    const sub = (repo?.subGroup ?? '').trim()
    if (!sub) {
      uncategorized++
      continue
    }
    const key = sub.toLowerCase()
    bySubGroup[key] = (bySubGroup[key] ?? 0) + 1
  }
  return {
    total: repos.length,
    uncategorized,
    bySubGroup,
  }
}

export function filterStarReposBySubGroup<T extends { subGroup?: string }>(
  repos: T[],
  selectedSubGroup: string | null,
): T[] {
  if (selectedSubGroup === null) {
    return repos
  }
  if (selectedSubGroup === UNCATEGORIZED_SUBGROUP) {
    return repos.filter(repo => !(repo?.subGroup ?? '').trim())
  }
  const target = selectedSubGroup.trim().toLowerCase()
  return repos.filter(repo => (repo?.subGroup ?? '').trim().toLowerCase() === target)
}

export function filterStarReposBySearch<T extends {
  name?: string
  source?: string
  url?: string
  subGroup?: string
  note?: string
}>(repos: T[], search: string): T[] {
  const query = search.trim().toLowerCase()
  if (!query) return repos
  return repos.filter(repo => {
    const haystack = [
      repo.name,
      repo.source,
      repo.url,
      repo.subGroup,
      repo.note,
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return haystack.includes(query)
  })
}

export function filterStarItemsByVisibleRepos<T extends { repoUrl?: string }>(
  items: T[],
  visibleRepos: { url?: string }[],
  subGroupActive: boolean,
): T[] {
  if (!subGroupActive) return items
  const allowed = new Set(
    visibleRepos
      .map(r => (r?.url ?? '').trim().toLowerCase())
      .filter(Boolean),
  )
  return items.filter(item => allowed.has((item?.repoUrl ?? '').trim().toLowerCase()))
}

export function mcpCandidateSelectionKey(item: { repoUrl: string; id: string }): string {
  return `${item.repoUrl}::${item.id}`
}

export function buildImportMCPPayload(
  selectedKeys: Iterable<string>,
  items: { repoUrl: string; id: string }[],
): { repoUrl: string; candidateId: string }[] {
  const byKey = new Map<string, { repoUrl: string; id: string }>()
  for (const item of items) {
    byKey.set(mcpCandidateSelectionKey(item), item)
  }
  const out: { repoUrl: string; candidateId: string }[] = []
  for (const key of selectedKeys) {
    const matched = byKey.get(key)
    if (!matched) continue
    out.push({ repoUrl: matched.repoUrl, candidateId: matched.id })
  }
  return out
}

export function getStarredRepoListState({
  isLoading,
  skillCount,
}: {
  isLoading: boolean
  skillCount: number
}): StarredRepoListState {
  return getListLoadState({ isLoading, itemCount: skillCount })
}

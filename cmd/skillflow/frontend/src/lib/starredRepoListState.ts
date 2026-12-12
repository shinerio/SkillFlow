import { getListLoadState, type ListLoadState } from './listLoadState.js'

export type StarredRepoListState = ListLoadState
export type StarRepoKind = 'skill' | 'subagent' | 'mcp'

export function normalizeStarRepoKind(raw?: string | null): StarRepoKind {
  const normalized = (raw ?? '').trim().toLowerCase()
  if (normalized === 'subagent' || normalized === 'mcp') {
    return normalized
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
  const lower = kind.trim().toLowerCase()
  if (lower === 'skill' || lower === 'subagent' || lower === 'mcp') {
    return { kind: lower, currentRepo: null }
  }
  // Legacy /starred/:repoEncoded route compatibility
  return { kind: 'skill', currentRepo: decodeURIComponent(kind) }
}

export function buildStarredRepoPath(kind: StarRepoKind, repoURL?: string | null): string {
  const normalized = normalizeStarRepoKind(kind)
  if (!repoURL) {
    return normalized === 'skill' ? '/starred' : `/starred/${normalized}`
  }
  return `/starred/${normalized}/${encodeURIComponent(repoURL)}`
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

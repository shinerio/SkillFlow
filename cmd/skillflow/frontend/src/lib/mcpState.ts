export type MCPMissingSecret = {
  serverName: string
  kind: 'env' | 'header' | string
  key: string
}

export type MCPKeyMeta = {
  key: string
  secret: boolean
  configured: boolean
  valuePreview?: string
}

export type MCPServerCardItem = {
  name: string
  description?: string
  enabled: boolean
  transport: 'stdio' | 'http' | 'sse' | string
  command?: string
  args?: string[]
  envKeys?: MCPKeyMeta[]
  url?: string
  headerKeys?: MCPKeyMeta[]
  readyToPush: boolean
  missingSecrets?: MCPMissingSecret[]
  pushedAgents?: string[]
  managedAgents?: string[]
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

export function filterAndSortMCPServers<T extends MCPServerCardItem>(
  servers: T[],
  search: string,
  sortOrder: 'asc' | 'desc',
): T[] {
  const query = search.trim().toLowerCase()
  const filtered = query
    ? servers.filter(srv =>
        srv.name.toLowerCase().includes(query) ||
        (srv.description ?? '').toLowerCase().includes(query) ||
        (srv.command ?? '').toLowerCase().includes(query) ||
        (srv.url ?? '').toLowerCase().includes(query) ||
        (srv.args ?? []).some(a => a.toLowerCase().includes(query)),
      )
    : servers

  return [...filtered].sort((a, b) => {
    const cmp = collator.compare(a.name, b.name)
    return sortOrder === 'asc' ? cmp : -cmp
  })
}

// toggleBatchReadyServer enforces the local-secret gate on UI selection:
// servers with readyToPush === false cannot be added to a push selection.
export function toggleBatchReadyServer(
  selectedNames: string[],
  server: Pick<MCPServerCardItem, 'name' | 'readyToPush'>,
): string[] {
  if (selectedNames.includes(server.name)) {
    return selectedNames.filter(n => n !== server.name)
  }
  if (!server.readyToPush) {
    return selectedNames
  }
  return [...selectedNames, server.name]
}

export function selectAllReadyVisibleServers(
  visibleServers: Pick<MCPServerCardItem, 'name' | 'readyToPush'>[],
): string[] {
  return visibleServers.filter(s => s.readyToPush).map(s => s.name)
}

export function canStartMCPBatchPush(
  selectedServerNames: string[],
  selectedAgentNames: string[],
  serversByName: Map<string, Pick<MCPServerCardItem, 'readyToPush'>>,
): boolean {
  if (selectedServerNames.length === 0 || selectedAgentNames.length === 0) {
    return false
  }
  return selectedServerNames.every(name => serversByName.get(name)?.readyToPush === true)
}

export function formatMCPMissingSecretKeys(items?: MCPMissingSecret[]): string {
  if (!items || items.length === 0) return ''
  return items.map(i => i.key).join(', ')
}

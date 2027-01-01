import type { CustomAgentDraft } from './agentSettings'

export const LOCAL_HOST_ID = 'local'
const REMOTE_PREFIX = 'remote:'

export type RemoteAuthMethod =
  | 'ssh_agent'
  | 'ssh_config'
  | 'local_key_file'
  | 'vault_key'
  | 'vault_password'

export type HostConnectionState =
  | 'disconnected'
  | 'connecting'
  | 'connected'
  | 'vault_locked'
  | 'host_key_untrusted'
  | 'auth_failed'
  | 'unreachable'

export type SSHConfig = {
  host: string
  port: number
  user: string
  authMethod: RemoteAuthMethod
  sshConfigAlias?: string
  proxyJump?: string
  connectTimeoutSec: number
}

export type RemoteAgentProfile = {
  name: string
  kind: string
  scanDirs: string[]
  pushDir: string
  memoryPath: string
  rulesDir: string
  agentsDir: string
  mcpConfigPath: string
  hooksConfigPath?: string
  enabled: boolean
  custom: boolean
}

export type RemotePersonaRoots = {
  orca?: string
  openclaw?: string
  hermes?: string
}

export type RemotePersonaBinding = {
  personaId: string
  remotePath: string
  hostBotId?: string
  autoSync: boolean
}

export type RemoteHostSummary = {
  id: string
  name: string
  tags: string[]
  enabled: boolean
  hidden?: boolean
  endpointLabel: string
  authMethod: RemoteAuthMethod
  remoteOs: string
  remoteHome: string
  autoSyncOnline: boolean
  state: HostConnectionState
  latencyMs?: number
  lastConnectedAt?: string
  lastSyncedStateAt?: string
  lastError?: string
  pendingFingerprint?: string
  hostKeyFingerprint?: string
  agentCount: number
  enabledAgentCount: number
  personaBindingCount: number
  outdatedSkillCount: number
}

export type RemoteHostDetail = RemoteHostSummary & {
  ssh: SSHConfig
  localKeyPath?: string
  hasVaultSecret: boolean
  agents: RemoteAgentProfile[]
  personaRoots: RemotePersonaRoots
  personaBindings: RemotePersonaBinding[]
}

export type SecretUpdate = {
  password?: string
  privateKeyPem?: string
  passphrase?: string
  clear?: boolean
}

export type SaveRemoteHostCommand = {
  id?: string
  name: string
  tags?: string[]
  enabled: boolean
  autoSyncOnline: boolean
  ssh: SSHConfig
  localKeyPath?: string
  trustedFingerprint?: string
  secretUpdate?: SecretUpdate
  agents?: RemoteAgentProfile[]
  personaRoots?: RemotePersonaRoots
}

export type TestHostConnectionCommand = {
  hostId?: string
  ssh: SSHConfig
  localKeyPath?: string
  trustedFingerprint?: string
  secretUpdate?: SecretUpdate
}

export type HostConnectionTestResult = {
  ok: boolean
  needsHostKeyTrust?: boolean
  hostKeyMismatch?: boolean
  vaultLocked?: boolean
  fingerprint?: string
  expectedFingerprint?: string
  keyType?: string
  remoteOs?: string
  remoteHome?: string
  latencyMs?: number
  error?: string
}

export type DiscoveredRemoteAgent = {
  kind: string
  name: string
  scanDirs: string[]
  pushDir: string
  memoryPath: string
  rulesDir: string
  agentsDir: string
  mcpConfigPath: string
  hooksConfigPath?: string
  existsOnHost: boolean
  alreadyConfigured: boolean
}

export type BatchTargetOpResult = {
  targetKey: string
  hostId: string
  agentName: string
  ok: boolean
  errorCode?: string
  errorMessage?: string
}

export type TargetRef = {
  hostId: string
  agentName: string
  isLocal: boolean
}

export function buildRemoteTargetKey(hostId: string, agentName: string): string {
  const h = hostId.trim()
  const a = agentName.trim()
  if (!h || h === LOCAL_HOST_ID) return a
  return `${REMOTE_PREFIX}${h}:${a}`
}

export function parseTargetKey(raw: string): TargetRef {
  const trimmed = (raw ?? '').trim()
  if (trimmed.startsWith(REMOTE_PREFIX)) {
    const rest = trimmed.slice(REMOTE_PREFIX.length)
    const idx = rest.indexOf(':')
    if (idx > 0 && idx < rest.length - 1) {
      const hostId = rest.slice(0, idx).trim()
      const agentName = rest.slice(idx + 1).trim()
      if (hostId && agentName) {
        if (hostId === LOCAL_HOST_ID) {
          return { hostId: LOCAL_HOST_ID, agentName, isLocal: true }
        }
        return { hostId, agentName, isLocal: false }
      }
    }
  }
  return { hostId: LOCAL_HOST_ID, agentName: trimmed, isLocal: true }
}

export function isRemoteTargetKey(raw: string): boolean {
  return !parseTargetKey(raw).isLocal
}

export function formatTargetLabel(raw: string, hostNameById?: ReadonlyMap<string, string>): string {
  const ref = parseTargetKey(raw)
  if (ref.isLocal) return ref.agentName
  const hostName = hostNameById?.get(ref.hostId) ?? ref.hostId
  return `${hostName} / ${ref.agentName}`
}

export type HostTargetGroup<T> = {
  hostId: string
  hostName: string
  isLocal: boolean
  hostState: HostConnectionState
  items: T[]
}

export function groupTargetsByHost<
  T extends {
    agentName: string
    hostId?: string
    hostName?: string
    isLocal?: boolean
    hostState?: string
  },
>(items: readonly T[], localLabel = 'Local'): HostTargetGroup<T>[] {
  const groups = new Map<string, HostTargetGroup<T>>()
  for (const item of items) {
    const ref = parseTargetKey(item.agentName)
    const isLocal = item.isLocal ?? ref.isLocal
    const hostId = isLocal ? LOCAL_HOST_ID : (item.hostId || ref.hostId)
    const hostName = isLocal ? localLabel : (item.hostName || hostId)
    const hostState = (isLocal ? 'connected' : (item.hostState || 'disconnected')) as HostConnectionState
    let group = groups.get(hostId)
    if (!group) {
      group = { hostId, hostName, isLocal, hostState, items: [] }
      groups.set(hostId, group)
    }
    group.items.push(item)
  }
  const ordered = Array.from(groups.values())
  ordered.sort((a, b) => {
    if (a.isLocal !== b.isLocal) return a.isLocal ? -1 : 1
    return a.hostName.localeCompare(b.hostName)
  })
  return ordered
}

export function summarizeLocalAndRemoteTargets(targetKeys: readonly string[]): {
  localCount: number
  remoteCount: number
} {
  let localCount = 0
  let remoteCount = 0
  for (const key of targetKeys) {
    if (isRemoteTargetKey(key)) remoteCount += 1
    else if (key.trim()) localCount += 1
  }
  return { localCount, remoteCount }
}

export type RemoteCustomAgentValidationResult =
  | { ok: true }
  | { ok: false; reason: 'name_required' | 'path_required' | 'duplicate_name' }

export function validateRemoteCustomAgentDraft(
  draft: CustomAgentDraft,
  agents: readonly { name: string }[],
): RemoteCustomAgentValidationResult {
  const normalizedName = draft.name.trim().toLowerCase()
  if (!normalizedName) {
    return { ok: false, reason: 'name_required' }
  }
  const hasAnyPath = [
    draft.pushDir,
    ...draft.scanDirs,
    draft.memoryPath,
    draft.rulesDir,
    draft.agentsDir,
    draft.mcpConfigPath,
    draft.hooksConfigPath,
  ].some(p => (p ?? '').trim().length > 0)
  if (!hasAnyPath) {
    return { ok: false, reason: 'path_required' }
  }
  if (agents.some(agent => agent.name.trim().toLowerCase() === normalizedName)) {
    return { ok: false, reason: 'duplicate_name' }
  }
  return { ok: true }
}

export function buildRemoteCustomAgentProfile(draft: CustomAgentDraft): RemoteAgentProfile {
  const pushDir = draft.pushDir.trim()
  const scanDirs = draft.scanDirs.map(p => p.trim()).filter(Boolean)
  return {
    name: draft.name.trim(),
    kind: 'custom',
    pushDir,
    scanDirs: scanDirs.length > 0 ? scanDirs : (pushDir ? [pushDir] : []),
    memoryPath: draft.memoryPath.trim(),
    rulesDir: draft.rulesDir.trim(),
    agentsDir: draft.agentsDir.trim(),
    mcpConfigPath: (draft.mcpConfigPath ?? '').trim(),
    hooksConfigPath: (draft.hooksConfigPath ?? '').trim(),
    enabled: true,
    custom: true,
  }
}

export function updateRemoteAgentPushDir(agent: RemoteAgentProfile, nextPushDir: string): RemoteAgentProfile {
  const prevPush = agent.pushDir.trim()
  const prevScans = agent.scanDirs ?? []
  const shouldSyncScans =
    prevScans.length === 0 || (prevScans.length === 1 && prevScans[0].trim() === prevPush)
  const trimmedNext = nextPushDir.trim()
  return {
    ...agent,
    pushDir: nextPushDir,
    scanDirs: shouldSyncScans ? (trimmedNext ? [trimmedNext] : []) : prevScans,
  }
}

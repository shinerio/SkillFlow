import { backendClient } from './backendClient'
import type { SkillInstallTarget, SkillInstallStatusEntry } from './skillInstall'
import type {
  BatchTargetOpResult,
  DiscoveredRemoteAgent,
  HostConnectionTestResult,
  RemoteAgentProfile,
  RemoteHostDetail,
  RemoteHostSummary,
  SaveRemoteHostCommand,
  TestHostConnectionCommand,
} from './remoteHosts'

export type InstallSkillResultEntry = {
  agentName: string
  mode: string
  downgraded?: boolean
  overwroteUnmanaged?: boolean
}

export type InstallNameConflict = {
  agentName: string
  existingSkillId: string
  existingCategory: string
}

export type InstallSkillResult = {
  Results: InstallSkillResultEntry[]
  Conflicts: InstallNameConflict[]
}

export const GetGitConflictPending = () => backendClient.invoke<boolean>('GetGitConflictPending')
export const ResolveGitConflict = (useLocal: boolean) => backendClient.invoke<void>('ResolveGitConflict', useLocal)
export const SetSkippedUpdateVersion = (version: string) => backendClient.invoke<void>('SetSkippedUpdateVersion', version)

export const BackupNow = () => backendClient.invoke<void>('BackupNow')
export const GetConfig = () => backendClient.invoke<any>('GetConfig')
export const GetLastBackupChanges = () => backendClient.invoke<any[]>('GetLastBackupChanges')
export const GetLastBackupCompletedAt = () => backendClient.invoke<string>('GetLastBackupCompletedAt')
export const RestoreFromCloud = () => backendClient.invoke<void>('RestoreFromCloud')

export const ListSkills = () => backendClient.invoke<any[]>('ListSkills')
export const ListCategories = () => backendClient.invoke<string[]>('ListCategories')
export const MoveSkillCategory = (skillID: string, category: string) => backendClient.invoke<void>('MoveSkillCategory', skillID, category)
export const DeleteSkills = (skillIDs: string[]) => backendClient.invoke<void>('DeleteSkills', skillIDs)
export const ImportLocal = (dir: string, category: string) => backendClient.invoke<any>('ImportLocal', dir, category)
export const GetSkillMeta = (skillID: string) => backendClient.invoke<any>('GetSkillMeta', skillID)
export const GetSkillMetaByPath = (path: string) => backendClient.invoke<any>('GetSkillMetaByPath', path)
export const ReadSkillFileContent = (path: string) => backendClient.invoke<string>('ReadSkillFileContent', path)
export const SaveConfig = (cfg: any) => backendClient.invoke<void>('SaveConfig', cfg)
export const ListSkillInstallTargets = () => backendClient.invoke<SkillInstallTarget[]>('ListSkillInstallTargets')
export const GetSkillInstallStatus = (skillID: string) => backendClient.invoke<SkillInstallStatusEntry[]>('GetSkillInstallStatus', skillID)
export const InstallSkillToAgents = (skillID: string, agentNames: string[]) => backendClient.invoke<InstallSkillResult>('InstallSkillToAgents', skillID, agentNames)
export const UninstallSkillFromAgents = (skillID: string, agentNames: string[]) => backendClient.invoke<void>('UninstallSkillFromAgents', skillID, agentNames)
export const CreateCategory = (name: string) => backendClient.invoke<void>('CreateCategory', name)
export const RenameCategory = (oldName: string, newName: string) => backendClient.invoke<void>('RenameCategory', oldName, newName)
export const DeleteCategory = (name: string) => backendClient.invoke<void>('DeleteCategory', name)

export const GetEnabledAgents = () => backendClient.invoke<any[]>('GetEnabledAgents')
export const GetAgentMemoryPreview = (agentName: string) => backendClient.invoke<any>('GetAgentMemoryPreview', agentName)
export const ListAgentSkills = (agentName: string) => backendClient.invoke<any[]>('ListAgentSkills', agentName)
export const DeleteAgentSkill = (agentName: string, skillPath: string) => backendClient.invoke<void>('DeleteAgentSkill', agentName, skillPath)
export const ScanAgentSkills = (agentName: string) => backendClient.invoke<any[]>('ScanAgentSkills', agentName)
export const PullFromAgent = (agentName: string, skillPaths: string[], category: string) => backendClient.invoke<any[]>('PullFromAgent', agentName, skillPaths, category)
export const PullFromAgentForce = (agentName: string, skillPaths: string[], category: string) => backendClient.invoke<void>('PullFromAgentForce', agentName, skillPaths, category)

export const CreateModuleMemory = (name: string, content: string) => backendClient.invoke<any>('CreateModuleMemory', name, content)
export const DeleteModuleMemory = (name: string) => backendClient.invoke<void>('DeleteModuleMemory', name)
export const GetAllMemoryPushConfigs = () => backendClient.invoke<any[]>('GetAllMemoryPushConfigs')
export const GetAllMemoryPushStatuses = () => backendClient.invoke<any[]>('GetAllMemoryPushStatuses')
export const GetMainMemory = () => backendClient.invoke<any>('GetMainMemory')
export const ListModuleMemories = () => backendClient.invoke<any[]>('ListModuleMemories')
export const PushSelectedMemory = (agentTypes: string[], moduleNames: string[], mode: string) => backendClient.invoke<any[]>('PushSelectedMemory', agentTypes, moduleNames, mode)
export const SaveMainMemory = (content: string) => backendClient.invoke<any>('SaveMainMemory', content)
export const SaveMemoryPushConfig = (agentType: string, mode: string, autoPush: boolean) => backendClient.invoke<void>('SaveMemoryPushConfig', agentType, mode, autoPush)
export const SaveModuleMemory = (name: string, content: string) => backendClient.invoke<any>('SaveModuleMemory', name, content)
export const SetModuleMemoryEnabled = (name: string, enabled: boolean) => backendClient.invoke<any>('SetModuleMemoryEnabled', name, enabled)

export const CancelImportPrompts = (sessionID: string) => backendClient.invoke<void>('CancelImportPrompts', sessionID)
export const CompleteImportPrompts = (sessionID: string, overwriteNames: string[]) => backendClient.invoke<number>('CompleteImportPrompts', sessionID, overwriteNames)
export const CreatePrompt = (name: string, description: string, category: string, content: string, imageURLs: string[], webLinksMarkdown: string) => backendClient.invoke<any>('CreatePrompt', name, description, category, content, imageURLs, webLinksMarkdown)
export const DeletePrompt = (name: string) => backendClient.invoke<void>('DeletePrompt', name)
export const ListPromptCategories = () => backendClient.invoke<string[]>('ListPromptCategories')
export const ListPrompts = () => backendClient.invoke<any[]>('ListPrompts')
export const MovePromptCategory = (name: string, category: string) => backendClient.invoke<void>('MovePromptCategory', name, category)
export const UpdatePrompt = (originalName: string, name: string, description: string, category: string, content: string, imageURLs: string[], webLinksMarkdown: string) => backendClient.invoke<any>('UpdatePrompt', originalName, name, description, category, content, imageURLs, webLinksMarkdown)
export const CreatePromptCategory = (name: string) => backendClient.invoke<void>('CreatePromptCategory', name)
export const RenamePromptCategory = (oldName: string, newName: string) => backendClient.invoke<void>('RenamePromptCategory', oldName, newName)
export const DeletePromptCategory = (name: string) => backendClient.invoke<void>('DeletePromptCategory', name)

export const ListCloudProviders = () => backendClient.invoke<any[]>('ListCloudProviders')
export const TestProxyConnection = (targetURL: string, proxy: any) => backendClient.invoke<any>('TestProxyConnection', targetURL, proxy)
export const CheckAppUpdateAndNotify = () => backendClient.invoke<any>('CheckAppUpdateAndNotify')

export type StarRepoGroup = {
  id: string
  name?: string
  builtin: boolean
  subGroups?: string[]
}

export type StarRepoItem = {
  kind: string
  subGroup?: string
  note?: string
  url: string
  name: string
  source: string
  localDir?: string
  lastSync?: string
  syncError?: string
}

export const ListStarRepoGroups = () => backendClient.invoke<StarRepoGroup[]>('ListStarRepoGroups')
export const CreateStarRepoGroup = (name: string) => backendClient.invoke<StarRepoGroup>('CreateStarRepoGroup', name)
export const RenameStarRepoGroup = (groupID: string, newName: string) => backendClient.invoke<StarRepoGroup>('RenameStarRepoGroup', groupID, newName)
export const DeleteStarRepoGroup = (groupID: string) => backendClient.invoke<void>('DeleteStarRepoGroup', groupID)
export const CreateStarRepoSubGroup = (groupID: string, name: string) => backendClient.invoke<void>('CreateStarRepoSubGroup', groupID, name)
export const RenameStarRepoSubGroup = (groupID: string, oldName: string, newName: string) => backendClient.invoke<void>('RenameStarRepoSubGroup', groupID, oldName, newName)
export const DeleteStarRepoSubGroup = (groupID: string, name: string) => backendClient.invoke<void>('DeleteStarRepoSubGroup', groupID, name)
export const UpdateStarRepoNote = (kind: string, repoURL: string, note: string) => backendClient.invoke<StarRepoItem>('UpdateStarRepoNote', kind, repoURL, note)
export const MoveStarRepoSubGroup = (kind: string, repoURL: string, subGroup: string) => backendClient.invoke<StarRepoItem>('MoveStarRepoSubGroup', kind, repoURL, subGroup)
export const ListStarredReposByKind = (kind: string) => backendClient.invoke<StarRepoItem[]>('ListStarredReposByKind', kind)
export const AddStarredRepoByKind = (kind: string, repoURL: string, subGroup = '', note = '') => backendClient.invoke<StarRepoItem>('AddStarredRepoByKind', kind, repoURL, subGroup, note)
export const AddStarredRepoWithCredentialsByKind = (kind: string, repoURL: string, username: string, password: string, subGroup = '', note = '') => backendClient.invoke<StarRepoItem>('AddStarredRepoWithCredentialsByKind', kind, repoURL, username, password, subGroup, note)
export const RemoveStarredRepoByKind = (kind: string, repoURL: string) => backendClient.invoke<void>('RemoveStarredRepoByKind', kind, repoURL)
export const UpdateStarredRepo = (repoURL: string) => backendClient.invoke<void>('UpdateStarredRepo', repoURL)
export const UpdateStarredReposByKind = (kind: string) => backendClient.invoke<void>('UpdateStarredReposByKind', kind)
export const ListAllStarSkills = () => backendClient.invoke<any[]>('ListAllStarSkills')
export const ListRepoStarSkills = (repoURL: string) => backendClient.invoke<any[]>('ListRepoStarSkills', repoURL)
export const ImportStarSkills = (skillPaths: string[], repoURL: string, category: string) => backendClient.invoke<void>('ImportStarSkills', skillPaths, repoURL, category)
export const ListAllStarSubagents = () => backendClient.invoke<any[]>('ListAllStarSubagents')
export const ListRepoStarSubagents = (repoURL: string) => backendClient.invoke<any[]>('ListRepoStarSubagents', repoURL)
export const ReadStarSubagentFile = (path: string) => backendClient.invoke<string>('ReadStarSubagentFile', path)
export const ImportStarSubagents = (filePaths: string[], repoURL: string, category: string, overwrite: boolean) => backendClient.invoke<{
  imported: number
  updated: number
  skipped: number
  names?: string[]
}>('ImportStarSubagents', filePaths, repoURL, category, overwrite)
export const ListAllStarMCPServers = () => backendClient.invoke<any[]>('ListAllStarMCPServers')
export const ListRepoStarMCPServers = (repoURL: string) => backendClient.invoke<any[]>('ListRepoStarMCPServers', repoURL)
export const ImportStarMCPServers = (items: { repoUrl: string; candidateId: string }[], overwrite: boolean) => backendClient.invoke<{
  imported: number
  skipped: number
  names?: string[]
}>('ImportStarMCPServers', items, overwrite)

export const ListSubagents = () => backendClient.invoke<any[]>('ListSubagents')
export const ListSubagentCategories = () => backendClient.invoke<string[]>('ListSubagentCategories')
export const ReadSubagentFile = (name: string) => backendClient.invoke<string>('ReadSubagentFile', name)
export const ImportSubagentsFromDir = (dir: string, source: string) => backendClient.invoke<number>('ImportSubagentsFromDir', dir, source)
export const DeleteSubagent = (name: string) => backendClient.invoke<void>('DeleteSubagent', name)
export const ListSubagentInstallTargets = () => backendClient.invoke<any[]>('ListSubagentInstallTargets')
export const InstallSubagentsToAgents = (names: string[], agentNames: string[]) => backendClient.invoke<number>('InstallSubagentsToAgents', names, agentNames)
export const UninstallSubagentsFromAgents = (names: string[], agentNames: string[]) => backendClient.invoke<void>('UninstallSubagentsFromAgents', names, agentNames)
export const GetSubagentInstallStatus = () => backendClient.invoke<Record<string, string[]>>('GetSubagentInstallStatus')
export const SyncBuiltinSubagentRepo = (uiLang: string) => backendClient.invoke<{
  repoUrl: string
  repoName: string
  lang: string
  localDir: string
  added: number
  updated: number
  unchanged: number
  total: number
  syncError?: string
  lastSyncAt?: string
}>('SyncBuiltinSubagentRepo', uiLang)
export const GetSubagentSourceInfo = (uiLang: string) => backendClient.invoke<{
  configLang: string
  effectiveLang: string
  repoUrl: string
  repoName: string
}>('GetSubagentSourceInfo', uiLang)
export const SwitchBuiltinSubagentSource = (lang: string, uiLang: string) => backendClient.invoke<{
  repoUrl: string
  repoName: string
  lang: string
  localDir: string
  added: number
  updated: number
  unchanged: number
  total: number
  syncError?: string
  lastSyncAt?: string
}>('SwitchBuiltinSubagentSource', lang, uiLang)
export const GetAgentSubagentsPreview = (agentName: string) => backendClient.invoke<any>('GetAgentSubagentsPreview', agentName)
export const RemoveAgentSubagent = (agentName: string, filePath: string) => backendClient.invoke<void>('RemoveAgentSubagent', agentName, filePath)
export const ImportAgentSubagent = (agentName: string, filePath: string) => backendClient.invoke<string>('ImportAgentSubagent', agentName, filePath)

export const ListMCPServers = () => backendClient.invoke<any[]>('ListMCPServers')
export const GetMCPServerDetail = (name: string) => backendClient.invoke<any>('GetMCPServerDetail', name)
export const SaveMCPServer = (input: any) => backendClient.invoke<any>('SaveMCPServer', input)
export const BatchSaveMCPServers = (inputs: any[]) => backendClient.invoke<any>('BatchSaveMCPServers', inputs)
export const DeleteMCPServer = (name: string, removeFromAgents: boolean) => backendClient.invoke<void>('DeleteMCPServer', name, removeFromAgents)
export const SetMCPServerEnabled = (name: string, enabled: boolean) => backendClient.invoke<any>('SetMCPServerEnabled', name, enabled)
export const ParseMCPJSONSnippet = (rawJSON: string) => backendClient.invoke<any[]>('ParseMCPJSONSnippet', rawJSON)
export const ListMCPPushTargets = () => backendClient.invoke<any[]>('ListMCPPushTargets')
export const SaveMCPPushConfig = (agentName: string, mode: string, autoPush: boolean) => backendClient.invoke<void>('SaveMCPPushConfig', agentName, mode, autoPush)
export const PreviewPushMCPServers = (cmd: any) => backendClient.invoke<any>('PreviewPushMCPServers', cmd)
export const PushMCPServers = (cmd: any) => backendClient.invoke<any[]>('PushMCPServers', cmd)
export const SyncMCPTarget = (agentName: string) => backendClient.invoke<any>('SyncMCPTarget', agentName)
export const UpdateMCPServerAgents = (serverName: string, agentNames: string[], forceOverwrite: boolean) => backendClient.invoke<any>('UpdateMCPServerAgents', serverName, agentNames, forceOverwrite)
export const ScanAllAgentMCPServers = () => backendClient.invoke<any[]>('ScanAllAgentMCPServers')
export const ImportMCPFromAgents = (cmd: any) => backendClient.invoke<any>('ImportMCPFromAgents', cmd)
export const GetAgentMCPPreview = (agentName: string) => backendClient.invoke<any>('GetAgentMCPPreview', agentName)
export const RemoveAgentMCPServer = (agentName: string, serverName: string) => backendClient.invoke<void>('RemoveAgentMCPServer', agentName, serverName)

export type VaultStatus = {
  initialized: boolean
  unlocked: boolean
}

export type PersonaPlatform = 'orca' | 'openclaw' | 'hermes' | 'custom'

export type PersonaPlatformRoots = {
  orca: string
  openclaw: string
  hermes: string
}

export type DiscoveredPersona = {
  platform: PersonaPlatform
  slug: string
  name: string
  agent?: string
  avatar?: string
  localPath: string
  fileCount: number
  skillCount: number
  hasSecrets: boolean
  alreadyManaged: boolean
  matchedPersonaId?: string
  matchedPersonaName?: string
}

export type PersonaHostBindingView = {
  hostId: string
  hostName: string
  isLocal: boolean
  hostState: string
  targetPath: string
  autoSync: boolean
  syncStatus: 'synced' | 'local_ahead' | 'mirror_ahead' | 'diverged' | 'conflict' | 'locked_secret' | 'unbound'
  localAhead: number
  mirrorAhead: number
  conflictCount: number
  lockedCount: number
  lastSyncedAt?: string
  lastSyncError?: string
}

export type PersonaSummary = {
  id: string
  platform: PersonaPlatform
  slug: string
  name: string
  description?: string
  avatar?: string
  agent?: string
  bound: boolean
  autoSync: boolean
  localPath?: string
  syncStatus: 'synced' | 'local_ahead' | 'mirror_ahead' | 'diverged' | 'conflict' | 'locked_secret' | 'unbound'
  fileCount: number
  memoryCount: number
  skillCount: number
  secretCount: number
  conflictCount: number
  lockedCount: number
  localAhead: number
  mirrorAhead: number
  lastSyncedAt?: string
  lastSyncError?: string
  updatedAt?: string
  hostBindings?: PersonaHostBindingView[]
}

export type PersonaFileEntry = {
  relPath: string
  group: 'core' | 'memory' | 'skills' | 'secret' | 'other'
  encrypted: boolean
  locked: boolean
  inLocal: boolean
  inMirror: boolean
  status: string
  size: number
}

export type PersonaSkillEntry = {
  name: string
  description: string
  relDir: string
}

export type PersonaConflictView = {
  relPath: string
  kind: 'both_modified' | 'local_modified_mirror_deleted' | 'mirror_modified_local_deleted'
  encrypted: boolean
  locked: boolean
  localExists: boolean
  mirrorExists: boolean
  localContent: string
  mirrorContent: string
}

export type PersonaDetail = PersonaSummary & {
  files: PersonaFileEntry[]
  skills: PersonaSkillEntry[]
  conflicts: PersonaConflictView[]
}

export type PersonaSyncReport = {
  personaId: string
  localToMirror: string[]
  mirrorToLocal: string[]
  deletedFromMirror: string[]
  deletedFromLocal: string[]
  conflicts: string[]
  lockedSecrets: string[]
}

export const GetVaultStatus = () => backendClient.invoke<VaultStatus>('GetVaultStatus')
export const InitializeVault = (password: string) => backendClient.invoke<VaultStatus>('InitializeVault', password)
export const UnlockVault = (password: string) => backendClient.invoke<VaultStatus>('UnlockVault', password)
export const LockVault = () => backendClient.invoke<VaultStatus>('LockVault')
export const ChangeVaultPassword = (oldPassword: string, newPassword: string) =>
  backendClient.invoke<VaultStatus>('ChangeVaultPassword', oldPassword, newPassword)

export const GetPersonaPlatformRoots = () => backendClient.invoke<PersonaPlatformRoots>('GetPersonaPlatformRoots')
export const SavePersonaPlatformRoots = (roots: PersonaPlatformRoots) =>
  backendClient.invoke<PersonaPlatformRoots>('SavePersonaPlatformRoots', roots)
export const DiscoverPersonas = () => backendClient.invoke<DiscoveredPersona[]>('DiscoverPersonas')
export const ListPersonas = () => backendClient.invoke<PersonaSummary[]>('ListPersonas')
export const GetPersonaDetail = (personaID: string) => backendClient.invoke<PersonaDetail>('GetPersonaDetail', personaID)
export const AdoptPersona = (cmd: { platform: PersonaPlatform; localPath: string; name?: string; slug?: string }) =>
  backendClient.invoke<{ persona: PersonaSummary; report: PersonaSyncReport }>('AdoptPersona', cmd)
export const GetPersonaDefaultRestorePath = (personaID: string) =>
  backendClient.invoke<string>('GetPersonaDefaultRestorePath', personaID)
export const BindRestoredPersona = (cmd: { personaId: string; localPath?: string }) =>
  backendClient.invoke<{ persona: PersonaSummary; report: PersonaSyncReport }>('BindRestoredPersona', cmd)
export const DeletePersona = (personaID: string, deleteMirror: boolean, deleteLocal: boolean) =>
  backendClient.invoke<void>('DeletePersona', personaID, deleteMirror, deleteLocal)
export const SetPersonaAutoSync = (personaID: string, enabled: boolean) =>
  backendClient.invoke<PersonaSummary>('SetPersonaAutoSync', personaID, enabled)
export const SyncPersona = (personaID: string) => backendClient.invoke<PersonaSyncReport>('SyncPersona', personaID)
export const SyncAllPersonas = () => backendClient.invoke<PersonaSyncReport[]>('SyncAllPersonas')
export const ReadPersonaFile = (personaID: string, relPath: string) =>
  backendClient.invoke<string>('ReadPersonaFile', personaID, relPath)
export const SavePersonaFile = (personaID: string, relPath: string, content: string) =>
  backendClient.invoke<PersonaDetail>('SavePersonaFile', personaID, relPath, content)
export const DeletePersonaFile = (personaID: string, relPath: string) =>
  backendClient.invoke<PersonaDetail>('DeletePersonaFile', personaID, relPath)
export const ResolvePersonaConflict = (cmd: {
  personaId: string
  relPath: string
  resolution: 'keep_local' | 'use_mirror' | 'manual_merge'
  mergedContent?: string
}) => backendClient.invoke<PersonaDetail>('ResolvePersonaConflict', cmd)
export const AddLibrarySkillsToPersona = (personaID: string, skillIDs: string[]) =>
  backendClient.invoke<PersonaDetail>('AddLibrarySkillsToPersona', personaID, skillIDs)
export const RemovePersonaSkill = (personaID: string, skillName: string) =>
  backendClient.invoke<PersonaDetail>('RemovePersonaSkill', personaID, skillName)

// Remote host management & multi-host operations
export const ListRemoteHosts = () => backendClient.invoke<RemoteHostSummary[]>('ListRemoteHosts')
export const GetRemoteHostDetail = (hostID: string) => backendClient.invoke<RemoteHostDetail>('GetRemoteHostDetail', hostID)
export const SaveRemoteHost = (cmd: SaveRemoteHostCommand) => backendClient.invoke<RemoteHostSummary>('SaveRemoteHost', cmd)
export const DeleteRemoteHost = (hostID: string, cleanupRemoteState: boolean) =>
  backendClient.invoke<void>('DeleteRemoteHost', hostID, cleanupRemoteState)
export const TestRemoteHostConnection = (cmd: TestHostConnectionCommand) =>
  backendClient.invoke<HostConnectionTestResult>('TestRemoteHostConnection', cmd)
export const TrustRemoteHostKey = (hostID: string, fingerprint: string) =>
  backendClient.invoke<void>('TrustRemoteHostKey', hostID, fingerprint)
export const ConnectRemoteHost = (hostID: string) => backendClient.invoke<RemoteHostSummary>('ConnectRemoteHost', hostID)
export const DisconnectRemoteHost = (hostID: string) => backendClient.invoke<void>('DisconnectRemoteHost', hostID)
export const RefreshRemoteHostState = (hostID: string) => backendClient.invoke<RemoteHostSummary>('RefreshRemoteHostState', hostID)
export const ProbeRemoteHostAgents = (hostID: string) =>
  backendClient.invoke<DiscoveredRemoteAgent[]>('ProbeRemoteHostAgents', hostID)
export const SaveRemoteHostAgents = (hostID: string, agents: RemoteAgentProfile[]) =>
  backendClient.invoke<RemoteHostSummary>('SaveRemoteHostAgents', hostID, agents)
export const SetRemoteHostHidden = (hostID: string, hidden: boolean) =>
  backendClient.invoke<RemoteHostSummary>('SetRemoteHostHidden', hostID, hidden)
export const SyncOutdatedSkillsToHost = (hostID: string) =>
  backendClient.invoke<BatchTargetOpResult[]>('SyncOutdatedSkillsToHost', hostID)
export const ReadAgentSkillFile = (agentName: string, skillPath: string) =>
  backendClient.invoke<string>('ReadAgentSkillFile', agentName, skillPath)

// Remote persona operations
export const GetPersonaPlatformRootsOnHost = (hostID: string) =>
  backendClient.invoke<PersonaPlatformRoots>('GetPersonaPlatformRootsOnHost', hostID)
export const SavePersonaPlatformRootsOnHost = (hostID: string, roots: PersonaPlatformRoots) =>
  backendClient.invoke<PersonaPlatformRoots>('SavePersonaPlatformRootsOnHost', hostID, roots)
export const DiscoverPersonasOnHost = (hostID: string) =>
  backendClient.invoke<DiscoveredPersona[]>('DiscoverPersonasOnHost', hostID)
export const AdoptPersonaOnHost = (cmd: {
  hostId: string
  platform: PersonaPlatform
  targetPath: string
  name?: string
  slug?: string
}) => backendClient.invoke<{ persona: PersonaSummary; report: PersonaSyncReport }>('AdoptPersonaOnHost', cmd)
export const BindPersonaToHost = (cmd: { personaId: string; hostId: string; targetPath?: string }) =>
  backendClient.invoke<{ persona: PersonaSummary; report: PersonaSyncReport }>('BindPersonaToHost', cmd)
export const UnbindPersonaFromHost = (personaID: string, hostID: string, deleteRemoteFiles: boolean) =>
  backendClient.invoke<PersonaDetail>('UnbindPersonaFromHost', personaID, hostID, deleteRemoteFiles)
export const GetPersonaDetailOnHost = (personaID: string, hostID: string) =>
  backendClient.invoke<PersonaDetail>('GetPersonaDetailOnHost', personaID, hostID)
export const SyncPersonaOnHost = (personaID: string, hostID: string) =>
  backendClient.invoke<PersonaSyncReport>('SyncPersonaOnHost', personaID, hostID)
export const SetPersonaAutoSyncOnHost = (personaID: string, hostID: string, enabled: boolean) =>
  backendClient.invoke<PersonaDetail>('SetPersonaAutoSyncOnHost', personaID, hostID, enabled)
export const ResolvePersonaConflictOnHost = (cmd: {
  personaId: string
  hostId: string
  relPath: string
  resolution: 'keep_local' | 'keep_target' | 'use_mirror' | 'manual_merge'
  mergedContent?: string
}) => backendClient.invoke<PersonaDetail>('ResolvePersonaConflictOnHost', cmd)

// HookCatalog & Starred Hooks
export type HookEvent =
  | 'session_start'
  | 'session_end'
  | 'user_prompt_submit'
  | 'pre_tool_use'
  | 'post_tool_use'
  | 'permission_request'
  | 'stop'
  | 'error'

export type HookHandlerType = 'command' | 'http' | 'prompt'
export type AdapterMaturity = 'verified' | 'experimental' | 'unsupported'

export type HookMatcher = {
  capabilities?: string[]
  pattern?: string
}

export type HookHandler = {
  type: HookHandlerType
  command?: string
  url?: string
  headers?: Record<string, string>
  prompt?: string
  timeoutSec?: number
  failClosed?: boolean
}

export type AgentHookOverride = {
  event?: HookEvent
  matcher?: HookMatcher
  command?: string
  enabled?: boolean
}

export type HookDefinition = {
  id: string
  name: string
  description?: string
  category?: string
  enabled: boolean
  event: HookEvent
  matcher?: HookMatcher
  handler: HookHandler
  env?: Record<string, string>
  secretEnvKeys?: string[]
  secretHeaderKeys?: string[]
  agentOverrides?: Record<string, AgentHookOverride>
  sourceRepoUrl?: string
  sourceSubPath?: string
  logicalKey?: string
  tags?: string[]
  createdAt?: string
  updatedAt?: string
}

export type HookSummary = {
  id: string
  name: string
  description?: string
  category: string
  enabled: boolean
  event: HookEvent
  handlerType: HookHandlerType
  capabilities?: string[]
  pattern?: string
  hasSecrets: boolean
  secretEnvKeys?: string[]
  secretHeaderKeys?: string[]
  scriptCount: number
  logicalKey?: string
  sourceRepoUrl?: string
  tags?: string[]
  selectedAgents?: string[]
  pushedAgents?: string[]
  updatedAt?: string
}

export type HookDetail = {
  hook: HookDefinition
  scripts: string[]
  hookDir: string
  hasSecrets: boolean
  vaultLocked: boolean
  secretEnv?: Record<string, string>
  secretHeaders?: Record<string, string>
}

export type SaveHookCommand = {
  originalId?: string
  hook: HookDefinition
  secretEnv?: Record<string, string>
  secretHeaders?: Record<string, string>
  updateSecrets?: boolean
  allowOverwrite?: boolean
}

export type HookPreset = {
  id: string
  name: string
  description: string
  category: string
  securityBlocking: boolean
  hook: HookDefinition
  scripts?: Record<string, string>
}

export type HookAgentCapability = {
  agentKind: string
  maturity: AdapterMaturity
  supportsHooks: boolean
  supportedEvents: HookEvent[]
  supportedHandlers: HookHandlerType[]
  blockingSemantics: string
  notes?: string
}

export type HookCompatibilityWarning = {
  hookId?: string
  hookName?: string
  code: string
  message: string
}

export type HookDriftConflict = {
  agentName: string
  hookId: string
  hookName: string
  nativeEvent: string
  existingSummary: string
  reason: string
}

export type HookTargetStatus = {
  agentName: string
  displayName: string
  agentKind: string
  hostId?: string
  hostName?: string
  isLocal: boolean
  hostState?: string
  hooksConfigPath: string
  custom: boolean
  maturity: AdapterMaturity
  supportsHooks: boolean
  blockingSemantics: string
  autoPush: boolean
  allowSecretPush: boolean
  selectedHookIds?: string[]
  pushedHookIds?: string[]
  status: 'neverPushed' | 'pendingPush' | 'synced' | 'error' | 'unsupported'
  managedCount: number
  lastPushedAt?: string
  lastError?: string
  warnings?: HookCompatibilityWarning[]
}

export type PushHookTargetResult = {
  agentName: string
  success: boolean
  error?: string
  conflicts?: HookDriftConflict[]
  warnings?: HookCompatibilityWarning[]
  managedCount: number
}

export type ObservedNativeHook = {
  agentName: string
  nativeEvent: string
  canonicalEvent?: HookEvent
  matcher?: string
  handlerType: HookHandlerType
  command?: string
  url?: string
  prompt?: string
  timeoutSec?: number
  failClosed?: boolean
  signature: string
  isManaged: boolean
  managedHookId?: string
}

export type AgentHooksPreview = {
  agentName: string
  hooksConfigPath: string
  fileExists: boolean
  supportsHooks: boolean
  maturity: AdapterMaturity
  parseError?: string
  hooks: ObservedNativeHook[]
}

export type HookDryRunRequest = {
  hookId: string
  stdinJson?: string
  executeHttp?: boolean
  timeoutSec?: number
}

export type HookDryRunResult = {
  exitCode: number
  stdout: string
  stderr: string
  durationMs: number
  simulated: boolean
  httpStatus?: number
  maskedSecretsCount?: number
  blocked: boolean
  notes?: string
}

export type StarHookEntry = {
  id: string
  hookId: string
  name: string
  description?: string
  category: string
  event: string
  handlerType: string
  command?: string
  url?: string
  scriptCount: number
  path: string
  subPath: string
  repoUrl: string
  repoName: string
  source: string
  logicalKey: string
  imported: boolean
  pushedAgents?: string[]
}

export const ListHooks = () => backendClient.invoke<HookSummary[]>('ListHooks')
export const GetHookDetail = (id: string) => backendClient.invoke<HookDetail>('GetHookDetail', id)
export const SaveHook = (input: SaveHookCommand) => backendClient.invoke<HookSummary>('SaveHook', input)
export const DeleteHook = (id: string, removeFromAgents: boolean) => backendClient.invoke<void>('DeleteHook', id, removeFromAgents)
export const SetHookEnabled = (id: string, enabled: boolean) => backendClient.invoke<HookSummary>('SetHookEnabled', id, enabled)
export const ListHookPresets = () => backendClient.invoke<HookPreset[]>('ListHookPresets')
export const ImportHookPreset = (presetID: string, overwrite: boolean) => backendClient.invoke<HookSummary>('ImportHookPreset', presetID, overwrite)
export const ListHookCapabilities = () => backendClient.invoke<HookAgentCapability[]>('ListHookCapabilities')
export const ListHookScripts = (hookID: string) => backendClient.invoke<string[]>('ListHookScripts', hookID)
export const ReadHookScript = (hookID: string, scriptName: string) => backendClient.invoke<string>('ReadHookScript', hookID, scriptName)
export const SaveHookScript = (hookID: string, scriptName: string, content: string) => backendClient.invoke<void>('SaveHookScript', hookID, scriptName, content)
export const DeleteHookScript = (hookID: string, scriptName: string) => backendClient.invoke<void>('DeleteHookScript', hookID, scriptName)
export const GetHookDir = (hookID: string) => backendClient.invoke<string>('GetHookDir', hookID)
export const ListHookPushTargets = () => backendClient.invoke<HookTargetStatus[]>('ListHookPushTargets')
export const SaveHookTargetConfig = (agentName: string, autoPush: boolean, allowSecretPush: boolean, selectedHookIDs: string[]) =>
  backendClient.invoke<void>('SaveHookTargetConfig', agentName, autoPush, allowSecretPush, selectedHookIDs)
export const SetHookTargets = (hookID: string, agentNames: string[]) => backendClient.invoke<void>('SetHookTargets', hookID, agentNames)
export const PreviewPushHooksTarget = (agentName: string) => backendClient.invoke<PushHookTargetResult>('PreviewPushHooksTarget', agentName)
export const PushHooksTarget = (agentName: string, forceOverwrite: boolean) => backendClient.invoke<PushHookTargetResult>('PushHooksTarget', agentName, forceOverwrite)
export const PushHookToTarget = (hookID: string, agentName: string, forceOverwrite: boolean) =>
  backendClient.invoke<PushHookTargetResult>('PushHookToTarget', hookID, agentName, forceOverwrite)
export const RemoveHookFromTarget = (hookID: string, agentName: string, forceOverwrite: boolean) =>
  backendClient.invoke<PushHookTargetResult>('RemoveHookFromTarget', hookID, agentName, forceOverwrite)
export const ScanAllAgentHooks = () => backendClient.invoke<ObservedNativeHook[]>('ScanAllAgentHooks')
export const AdoptAgentHooks = (items: { agentName: string; signature: string; name?: string; category?: string }[]) =>
  backendClient.invoke<{ imported: number; skipped: number; hookIds?: string[]; errors?: string[] }>('AdoptAgentHooks', items)
export const GetAgentHooksPreview = (agentName: string) => backendClient.invoke<AgentHooksPreview>('GetAgentHooksPreview', agentName)
export const DryRunHook = (req: HookDryRunRequest) => backendClient.invoke<HookDryRunResult>('DryRunHook', req)

export const ListAllStarHooks = () => backendClient.invoke<StarHookEntry[]>('ListAllStarHooks')
export const ListRepoStarHooks = (repoURL: string) => backendClient.invoke<StarHookEntry[]>('ListRepoStarHooks', repoURL)
export const ImportStarHooks = (items: { repoUrl: string; candidateId: string }[], overwrite: boolean) =>
  backendClient.invoke<{ imported: number; skipped: number; hookIds?: string[] }>('ImportStarHooks', items, overwrite)

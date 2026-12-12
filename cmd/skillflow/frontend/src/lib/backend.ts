import { backendClient } from './backendClient'
import type { SkillInstallTarget, SkillInstallStatusEntry } from './skillInstall'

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
export const DeleteSkill = (skillID: string) => backendClient.invoke<void>('DeleteSkill', skillID)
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
export const ListManagedAgentSkills = (agentName: string) => backendClient.invoke<any[]>('ListManagedAgentSkills', agentName)
export const ListAllAgentSkills = () => backendClient.invoke<any[]>('ListAllAgentSkills')
export const DeleteAgentSkill = (agentName: string, skillPath: string) => backendClient.invoke<void>('DeleteAgentSkill', agentName, skillPath)
export const ScanAgentSkills = (agentName: string) => backendClient.invoke<any[]>('ScanAgentSkills', agentName)
export const PullFromAgent = (agentName: string, skillPaths: string[], category: string) => backendClient.invoke<any[]>('PullFromAgent', agentName, skillPaths, category)
export const PullFromAgentForce = (agentName: string, skillPaths: string[], category: string) => backendClient.invoke<void>('PullFromAgentForce', agentName, skillPaths, category)
export const CreateAgentSkillGroup = (name: string) => backendClient.invoke<void>('CreateAgentSkillGroup', name)
export const RenameAgentSkillGroup = (oldName: string, newName: string) => backendClient.invoke<void>('RenameAgentSkillGroup', oldName, newName)
export const DeleteAgentSkillGroup = (name: string) => backendClient.invoke<void>('DeleteAgentSkillGroup', name)
export const AssignAgentSkillGroup = (skillName: string, groupName: string) => backendClient.invoke<void>('AssignAgentSkillGroup', skillName, groupName)
export const ClearAgentSkillGroup = (skillName: string) => backendClient.invoke<void>('ClearAgentSkillGroup', skillName)
export const SetAgentSkillEnabled = (agentName: string, skillName: string, enabled: boolean) => backendClient.invoke<void>('SetAgentSkillEnabled', agentName, skillName, enabled)
export const SetAgentSkillGroupEnabled = (agentName: string, groupName: string, enabled: boolean) => backendClient.invoke<void>('SetAgentSkillGroupEnabled', agentName, groupName, enabled)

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

export const ListStarredRepos = () => backendClient.invoke<any[]>('ListStarredRepos')
export const ListStarredReposByKind = (kind: string) => backendClient.invoke<any[]>('ListStarredReposByKind', kind)
export const AddStarredRepo = (repoURL: string) => backendClient.invoke<any>('AddStarredRepo', repoURL)
export const AddStarredRepoByKind = (kind: string, repoURL: string) => backendClient.invoke<any>('AddStarredRepoByKind', kind, repoURL)
export const AddStarredRepoWithCredentials = (repoURL: string, username: string, password: string) => backendClient.invoke<any>('AddStarredRepoWithCredentials', repoURL, username, password)
export const AddStarredRepoWithCredentialsByKind = (kind: string, repoURL: string, username: string, password: string) => backendClient.invoke<any>('AddStarredRepoWithCredentialsByKind', kind, repoURL, username, password)
export const RemoveStarredRepo = (repoURL: string) => backendClient.invoke<void>('RemoveStarredRepo', repoURL)
export const RemoveStarredRepoByKind = (kind: string, repoURL: string) => backendClient.invoke<void>('RemoveStarredRepoByKind', kind, repoURL)
export const UpdateStarredRepo = (repoURL: string) => backendClient.invoke<void>('UpdateStarredRepo', repoURL)
export const UpdateAllStarredRepos = () => backendClient.invoke<void>('UpdateAllStarredRepos')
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
export const GetSubagent = (name: string) => backendClient.invoke<any>('GetSubagent', name)
export const ReadSubagentFile = (name: string) => backendClient.invoke<string>('ReadSubagentFile', name)
export const ImportSubagentsFromDir = (dir: string, source: string) => backendClient.invoke<number>('ImportSubagentsFromDir', dir, source)
export const DeleteSubagent = (name: string) => backendClient.invoke<void>('DeleteSubagent', name)
export const ListSubagentInstallTargets = () => backendClient.invoke<any[]>('ListSubagentInstallTargets')
export const InstallSubagentsToAgents = (names: string[], agentNames: string[]) => backendClient.invoke<number>('InstallSubagentsToAgents', names, agentNames)
export const UninstallSubagentsFromAgents = (names: string[], agentNames: string[]) => backendClient.invoke<void>('UninstallSubagentsFromAgents', names, agentNames)
export const GetSubagentInstallStatus = () => backendClient.invoke<Record<string, string[]>>('GetSubagentInstallStatus')
export const SubagentRootDir = () => backendClient.invoke<string>('SubagentRootDir')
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
export const GetBuiltinSubagentRepoStatus = (uiLang: string) => backendClient.invoke<{
  repoUrl: string
  repoName: string
  lang: string
  localDir: string
  cloned: boolean
  gitInstalled: boolean
  libraryCount: number
  lastSyncAt?: string
}>('GetBuiltinSubagentRepoStatus', uiLang)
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
export const UpdateMCPServerAgents = (serverName: string, agentNames: string[], forceOverwrite: boolean) => backendClient.invoke<any>('UpdateMCPServerAgents', serverName, agentNames, forceOverwrite)
export const ScanAllAgentMCPServers = () => backendClient.invoke<any[]>('ScanAllAgentMCPServers')
export const ImportMCPFromAgents = (cmd: any) => backendClient.invoke<any>('ImportMCPFromAgents', cmd)
export const GetAgentMCPPreview = (agentName: string) => backendClient.invoke<any>('GetAgentMCPPreview', agentName)
export const RemoveAgentMCPServer = (agentName: string, serverName: string) => backendClient.invoke<void>('RemoveAgentMCPServer', agentName, serverName)

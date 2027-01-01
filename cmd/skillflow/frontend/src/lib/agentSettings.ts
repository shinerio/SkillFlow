export type CustomAgentDraft = {
  name: string
  pushDir: string
  scanDirs: string[]
  memoryPath: string
  rulesDir: string
  agentsDir: string
  mcpConfigPath: string
  hooksConfigPath: string
}

type AgentNameLike = {
  name: string
}

type ValidationResult =
  | { ok: true }
  | { ok: false; reason: 'required_fields' | 'duplicate_name' }

export function createEmptyCustomAgentDraft(): CustomAgentDraft {
  return {
    name: '',
    pushDir: '',
    scanDirs: [],
    memoryPath: '',
    rulesDir: '',
    agentsDir: '',
    mcpConfigPath: '',
    hooksConfigPath: '',
  }
}

export function validateCustomAgentDraft(
  draft: CustomAgentDraft,
  agents: AgentNameLike[],
): ValidationResult {
  const normalizedName = draft.name.trim().toLowerCase()
  const pushDir = draft.pushDir.trim()
  const memoryPath = draft.memoryPath.trim()
  const rulesDir = draft.rulesDir.trim()

  if (!normalizedName || !pushDir || !memoryPath || !rulesDir) {
    return { ok: false, reason: 'required_fields' }
  }

  const duplicated = agents.some(agent => agent.name.trim().toLowerCase() === normalizedName)
  if (duplicated) {
    return { ok: false, reason: 'duplicate_name' }
  }

  return { ok: true }
}

export function buildCustomAgentProfile(draft: CustomAgentDraft) {
  const pushDir = draft.pushDir.trim()
  const scanDirs = draft.scanDirs
    .map(path => path.trim())
    .filter(path => path.length > 0)
  const normalizedScanDirs = scanDirs.length > 0 ? scanDirs : (pushDir ? [pushDir] : [])
  return {
    name: draft.name.trim(),
    pushDir,
    scanDirs: normalizedScanDirs,
    memoryPath: draft.memoryPath.trim(),
    rulesDir: draft.rulesDir.trim(),
    agentsDir: draft.agentsDir.trim(),
    mcpConfigPath: (draft.mcpConfigPath ?? '').trim(),
    hooksConfigPath: (draft.hooksConfigPath ?? '').trim(),
    enabled: true,
    custom: true,
  }
}

// Pure logic shared by the My Skills manage-install dialog, the skill card and
// the settings install-mode switch (issue #104). Kept framework-free so the
// node unit tests can exercise the diff/summary rules directly.

export type SkillInstallMode = 'symlink' | 'copy'

export function normalizeSkillInstallMode(value: unknown): SkillInstallMode {
  return value === 'copy' ? 'copy' : 'symlink'
}

export type SkillInstallTarget = {
  agentName: string
  displayName?: string
  agentKind?: string
  hostId?: string
  hostName?: string
  isLocal?: boolean
  hostState?: string
  supportsSymlink?: boolean
  dir: string
  dirExists: boolean
}

export type SkillInstallStatusEntry = {
  agentName: string
  displayName?: string
  agentKind?: string
  hostId?: string
  hostName?: string
  isLocal?: boolean
  hostState?: string
  outdated?: boolean
  dir: string
  dirExists: boolean
  installed: boolean
  mode?: string
  unmanagedExists: boolean
  foreignLink: boolean
  nameConflict: boolean
  conflictSkillId?: string
}

export type SkillInstallRow = {
  agentName: string
  displayName?: string
  agentKind?: string
  hostId?: string
  hostName?: string
  isLocal?: boolean
  hostState?: string
  supportsSymlink?: boolean
  outdated?: boolean
  dir: string
  dirExists: boolean
  installed: boolean
  mode: SkillInstallMode | null
  unmanagedExists: boolean
  foreignLink: boolean
  nameConflict: boolean
  conflictSkillId: string
}

// Targets are authoritative for which agents are offered; status entries add
// the reconciled install record state. An agent without a status entry is
// treated as not installed and unmanaged-free.
export function buildSkillInstallRows(
  targets: readonly SkillInstallTarget[],
  statuses: readonly SkillInstallStatusEntry[],
): SkillInstallRow[] {
  const statusByAgent = new Map(statuses.map(entry => [entry.agentName, entry]))
  return targets.map(target => {
    const status = statusByAgent.get(target.agentName)
    return {
      agentName: target.agentName,
      displayName: target.displayName ?? status?.displayName,
      agentKind: target.agentKind ?? status?.agentKind,
      hostId: target.hostId ?? status?.hostId,
      hostName: target.hostName ?? status?.hostName,
      isLocal: target.isLocal ?? status?.isLocal ?? true,
      hostState: target.hostState ?? status?.hostState,
      supportsSymlink: target.supportsSymlink ?? true,
      outdated: !!status?.outdated,
      dir: target.dir,
      dirExists: target.dirExists,
      installed: !!status?.installed,
      mode: status?.installed ? normalizeSkillInstallMode(status.mode) : null,
      unmanagedExists: !!status?.unmanagedExists,
      foreignLink: !!status?.foreignLink,
      nameConflict: !!status?.nameConflict,
      conflictSkillId: status?.conflictSkillId ?? '',
    }
  })
}

export function initialSkillInstallSelection(rows: readonly SkillInstallRow[]): Set<string> {
  return new Set(rows.filter(row => row.installed).map(row => row.agentName))
}

export type SkillInstallDiff = {
  toInstall: string[]
  toUninstall: string[]
}

// One-confirm delta: newly checked rows install, unchecked previously-installed
// rows uninstall. Rows blocked by a same-name conflict can never be installed.
export function diffSkillInstallSelection(
  initial: ReadonlySet<string>,
  next: ReadonlySet<string>,
  rows: readonly SkillInstallRow[],
): SkillInstallDiff {
  const toInstall: string[] = []
  const toUninstall: string[] = []
  for (const row of rows) {
    const wasSelected = initial.has(row.agentName)
    const isSelected = next.has(row.agentName)
    if (isSelected && !wasSelected && !row.nameConflict) toInstall.push(row.agentName)
    if (!isSelected && wasSelected && row.installed) toUninstall.push(row.agentName)
  }
  return { toInstall, toUninstall }
}

export function hasSkillInstallChanges(diff: SkillInstallDiff): boolean {
  return diff.toInstall.length > 0 || diff.toUninstall.length > 0
}

export type SkillInstallDiffSummary = {
  installCount: number
  uninstallCount: number
  copyRemovalCount: number
  symlinkRemovalCount: number
  unmanagedOverwriteCount: number
}

export function summarizeSkillInstallDiff(
  diff: SkillInstallDiff,
  rows: readonly SkillInstallRow[],
): SkillInstallDiffSummary {
  const rowByAgent = new Map(rows.map(row => [row.agentName, row]))
  let copyRemovalCount = 0
  let symlinkRemovalCount = 0
  for (const agentName of diff.toUninstall) {
    const row = rowByAgent.get(agentName)
    if (row?.mode === 'copy') copyRemovalCount += 1
    else symlinkRemovalCount += 1
  }
  let unmanagedOverwriteCount = 0
  for (const agentName of diff.toInstall) {
    const row = rowByAgent.get(agentName)
    if (row && (row.unmanagedExists || row.foreignLink)) unmanagedOverwriteCount += 1
  }
  return {
    installCount: diff.toInstall.length,
    uninstallCount: diff.toUninstall.length,
    copyRemovalCount,
    symlinkRemovalCount,
    unmanagedOverwriteCount,
  }
}

export interface SkillDeleteImpact {
  skillCount: number
  linkInstallCount: number
  copyInstallCount: number
}

// Delete confirmation impact: library files are deleted, managed symlink
// installs are removed from agents, copy installs are kept (subagent parity).
export function summarizeDeleteImpact(
  skills: readonly { id: string; installedModes?: Record<string, string> | null }[],
  ids: readonly string[],
): SkillDeleteImpact {
  const idSet = new Set(ids)
  let skillCount = 0
  let linkInstallCount = 0
  let copyInstallCount = 0
  for (const skill of skills) {
    if (!idSet.has(skill.id)) continue
    skillCount += 1
    for (const mode of Object.values(skill.installedModes ?? {})) {
      if (mode === 'copy') copyInstallCount += 1
      else linkInstallCount += 1
    }
  }
  return { skillCount, linkInstallCount, copyInstallCount }
}

// Card bottom row: installed-agent ToolIcons capped at 4 with a +N overflow,
// fed by install records (installedAgents), never the presence index.
export function summarizeInstalledAgents(installedAgents: readonly string[]) {
  const visibleAgents = installedAgents.slice(0, 4)
  return {
    visibleAgents,
    overflowCount: Math.max(0, installedAgents.length - visibleAgents.length),
    installed: installedAgents.length > 0,
  }
}

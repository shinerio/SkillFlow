import type { WailsEventSubscription } from './wailsEvents'

// Issue #104: the My Skills toolbar keeps only batch delete and import. Update
// detection/application is fully automatic, and installs are managed per skill
// through the manage-install dialog instead of push/auto-sync controls.
export type DashboardToolbarActionKey = 'batchDelete' | 'import'

const DASHBOARD_TOOLBAR_ACTION_KEYS: readonly DashboardToolbarActionKey[] = [
  'batchDelete',
  'import',
]

export function listDashboardToolbarActionKeys(): DashboardToolbarActionKey[] {
  return [...DASHBOARD_TOOLBAR_ACTION_KEYS]
}

export function createToolSkillsEventSubscriptions(load: () => void): readonly WailsEventSubscription[] {
  return [
    ['skills.updated', load],
  ] as const
}

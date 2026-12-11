// Presentation helpers for the My Skills detail dialog (issue #104).

export type SkillDetailInfo = {
  name: string
  category: string
  source: string
  sourceUrl: string | null
  sourceSubPath: string | null
  installedAt: unknown
  lastUpdateError: string | null
  lastUpdateErrorAt: unknown
}

function trimmedString(value: unknown): string | null {
  if (typeof value !== 'string') return null
  const trimmed = value.trim()
  return trimmed === '' ? null : trimmed
}

// ListSkills entries carry source/category/importedAt/lastUpdateError today.
// sourceUrl/sourceSubPath are rendered when present so the repository row
// lights up as soon as the read model exposes them.
export function buildSkillDetailInfo(skill: any): SkillDetailInfo {
  return {
    name: trimmedString(skill?.name) ?? '',
    category: trimmedString(skill?.category) ?? '',
    source: trimmedString(skill?.source) ?? 'manual',
    sourceUrl: trimmedString(skill?.sourceUrl),
    sourceSubPath: trimmedString(skill?.sourceSubPath),
    installedAt: skill?.installedAt ?? null,
    lastUpdateError: trimmedString(skill?.lastUpdateError),
    lastUpdateErrorAt: skill?.lastUpdateErrorAt ?? null,
  }
}

const GO_ZERO_TIME = '0001-01-01T00:00:00Z'

// Go serializes unset time.Time as the zero instant; treat it (and invalid
// values) as "unknown" instead of rendering a year-0001 date.
export function formatSkillTimestamp(value: unknown, locale: string): string | null {
  if (typeof value !== 'string' || value.trim() === '' || value === GO_ZERO_TIME) return null
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getUTCFullYear() <= 1) return null
  try {
    return date.toLocaleString(locale)
  } catch {
    return null
  }
}

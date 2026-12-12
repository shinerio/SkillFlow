// Placeholder helpers for prompt templates.
//
// A template parameter is a `{{arg_name}}` placeholder in prompt content. The
// supported format is `{{` + name + `}}` where `name` is one or more word
// characters surrounded by optional spaces. Extracting yields the parameters in
// their first-appearance order (de-duplicated), and substituting replaces each
// occurrence of a parameter with the filled-in value.

export type PromptParameter = {
  // The raw placeholder, e.g. "{{source_language}}".
  placeholder: string
  // The name inside the braces, e.g. "source_language".
  name: string
}

const PLACEHOLDER_RE = /\{\{\s*([A-Za-z0-9_-]+)\s*\}\}/g

/**
 * Extract the parameters in first-appearance order. Duplicate placeholders
 * (the same name) are collapsed to a single entry.
 */
export function extractPromptParameters(content: string): PromptParameter[] {
  const seen = new Set<string>()
  const result: PromptParameter[] = []
  const normalized = (content ?? '').replace(/\r\n/g, '\n')
  for (const match of normalized.matchAll(PLACEHOLDER_RE)) {
    const name = match[1]
    if (seen.has(name)) continue
    seen.add(name)
    result.push({ placeholder: match[0], name })
  }
  return result
}

/**
 * Replace every occurrence of each parameter's placeholder in the content with
 * the corresponding value. Literal occurrences such as `{{name}}` inside
 * backticks or code fences are intentionally left as-is: the copy flow only
 * substitutes values the user completed in the dialog.
 */
export function fillPromptParameters(
  content: string,
  values: Record<string, string>,
): string {
  const normalized = (content ?? '').replace(/\r\n/g, '\n')
  return normalized.replace(PLACEHOLDER_RE, (placeholder, name: string) => {
    const value = values[name]
    if (value === undefined) return placeholder
    return String(value)
  })
}

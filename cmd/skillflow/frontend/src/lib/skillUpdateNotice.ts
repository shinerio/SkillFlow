// Debounced aggregation of skills.updated / skills.update_failed events for the
// My Skills status strip (issue #104). One forced update emits one event per
// skill; the page must reload once per batch, not once per event, and failure
// notices repeat only after the skill's state changes.

export type SkillUpdatedPayload = {
  skillId: string
  skillName: string
  trigger: string
  localEditsBackedUp: boolean
}

export type SkillUpdateFailedPayload = {
  skillId: string
  skillName: string
  reason: string
  trigger: string
}

// Both Wails (emitRuntimeEvent) and the web ndjson bridge deliver payloads as
// JSON strings; tolerate plain objects too so tests and future transports work.
function parsePayloadObject(raw: unknown): Record<string, unknown> | null {
  let value: unknown = raw
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value)
    } catch {
      return null
    }
  }
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null
  return value as Record<string, unknown>
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

export function parseSkillUpdatedPayload(raw: unknown): SkillUpdatedPayload | null {
  const payload = parsePayloadObject(raw)
  if (!payload) return null
  const skillId = asString(payload.skillId)
  if (!skillId) return null
  return {
    skillId,
    skillName: asString(payload.skillName),
    trigger: asString(payload.trigger),
    localEditsBackedUp: payload.localEditsBackedUp === true,
  }
}

export function parseSkillUpdateFailedPayload(raw: unknown): SkillUpdateFailedPayload | null {
  const payload = parsePayloadObject(raw)
  if (!payload) return null
  const skillId = asString(payload.skillId)
  if (!skillId) return null
  return {
    skillId,
    skillName: asString(payload.skillName),
    reason: asString(payload.reason),
    trigger: asString(payload.trigger),
  }
}

export type SkillUpdateBatchSummary = {
  count: number
  backedUpCount: number
  skillIds: string[]
}

type TimerHandle = unknown

export type SkillUpdateAggregatorOptions = {
  onFlush: (summary: SkillUpdateBatchSummary) => void
  delayMs?: number
  setTimer?: (callback: () => void, delayMs: number) => TimerHandle
  clearTimer?: (handle: TimerHandle) => void
}

export type SkillUpdateAggregator = {
  push: (payload: SkillUpdatedPayload) => void
  flush: () => void
  dispose: () => void
}

const DEFAULT_DELAY_MS = 800

export function createSkillUpdateAggregator(options: SkillUpdateAggregatorOptions): SkillUpdateAggregator {
  const delayMs = options.delayMs ?? DEFAULT_DELAY_MS
  const setTimer = options.setTimer ?? ((callback, delay) => setTimeout(callback, delay))
  const clearTimer = options.clearTimer ?? (handle => clearTimeout(handle as ReturnType<typeof setTimeout>))

  const pending = new Map<string, SkillUpdatedPayload>()
  let timer: TimerHandle | null = null

  const cancelTimer = () => {
    if (timer !== null) {
      clearTimer(timer)
      timer = null
    }
  }

  const flush = () => {
    cancelTimer()
    if (pending.size === 0) return
    const entries = [...pending.values()]
    pending.clear()
    options.onFlush({
      count: entries.length,
      backedUpCount: entries.filter(entry => entry.localEditsBackedUp).length,
      skillIds: entries.map(entry => entry.skillId),
    })
  }

  return {
    push(payload) {
      const previous = pending.get(payload.skillId)
      pending.set(payload.skillId, {
        ...payload,
        localEditsBackedUp: payload.localEditsBackedUp || !!previous?.localEditsBackedUp,
      })
      cancelTimer()
      timer = setTimer(flush, delayMs)
    },
    flush,
    dispose() {
      cancelTimer()
      pending.clear()
    },
  }
}

export type UpdateFailureDeduper = {
  shouldNotify: (skillId: string, reason: string) => boolean
  clearSkill: (skillId: string) => void
}

// Same skill + same reason notifies once; a successful update (state change)
// re-arms notifications for that skill.
export function createUpdateFailureDeduper(): UpdateFailureDeduper {
  const notified = new Set<string>()
  const keyOf = (skillId: string, reason: string) => `${skillId}::${reason}`
  return {
    shouldNotify(skillId, reason) {
      const key = keyOf(skillId, reason)
      if (notified.has(key)) return false
      notified.add(key)
      return true
    },
    clearSkill(skillId) {
      const prefix = `${skillId}::`
      for (const key of [...notified]) {
        if (key.startsWith(prefix)) notified.delete(key)
      }
    },
  }
}

export type WailsEventHandler = (...args: any[]) => void
export type WailsEventSubscription = readonly [eventName: string, handler: WailsEventHandler]
export type WailsEventRegister = (eventName: string, handler: WailsEventHandler) => void | (() => void)

/**
 * Browser event transport for the headless server. It reads the daemon's
 * newline-delimited JSON event stream and exposes the same register signature
 * as Wails EventsOn, so every page keeps its existing subscription code.
 */
export function createWebEventRegister(): WailsEventRegister {
  const handlers = new Map<string, Set<WailsEventHandler>>()
  let reconnectDelay = 1000

  const connect = async () => {
    try {
      const response = await fetch('/events', {
        credentials: 'same-origin',
        headers: { Accept: 'application/x-ndjson' },
      })
      if (!response.ok || !response.body) throw new Error(`event stream status ${response.status}`)
      reconnectDelay = 1000
      const reader = response.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''
      for (;;) {
        const { done, value } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const lines = buffer.split('\n')
        buffer = lines.pop() ?? ''
        for (const line of lines) {
          if (!line.trim()) continue
          try {
            const event = JSON.parse(line) as { type?: string; payload?: unknown }
            const name = String(event.type ?? '')
            const targets = handlers.get(name)
            if (!targets) continue
            // emitRuntimeEvent serialises payloads to a JSON string; match it.
            const payload = JSON.stringify(event.payload === undefined ? null : event.payload)
            for (const handler of [...targets]) handler(payload)
          } catch (error) {
            console.warn('SkillFlow dropped invalid event', error)
          }
        }
      }
    } catch {
      // The server may be restarting; retry with capped exponential backoff.
    }
    window.setTimeout(() => void connect(), reconnectDelay)
    reconnectDelay = Math.min(reconnectDelay * 2, 30000)
  }
  void connect()

  return (eventName, handler) => {
    let set = handlers.get(eventName)
    if (!set) {
      set = new Set()
      handlers.set(eventName, set)
    }
    set.add(handler)
    return () => { set?.delete(handler) }
  }
}

export function subscribeToEvents(register: WailsEventRegister, subscriptions: readonly WailsEventSubscription[]) {
  const unsubscribers = subscriptions
    .map(([eventName, handler]) => register(eventName, handler))
    .filter((unsubscribe): unsubscribe is () => void => typeof unsubscribe === 'function')

  return () => {
    for (const unsubscribe of unsubscribers) {
      unsubscribe()
    }
  }
}

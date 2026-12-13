/**
 * Module-level stale-while-revalidate cache for page list data.
 *
 * Page components unmount on every tab switch, which used to discard their
 * fetched data and show a loading placeholder on each re-entry. This cache
 * keeps the last successful payload per key so a remounted page can render
 * instantly from the cache and revalidate silently in the background.
 *
 * Pure data helpers (no React) so they can be unit-tested in isolation.
 */

const cache = new Map<string, unknown>()
const versions = new Map<string, number>()

/** Last successful payload for the key, or undefined when never loaded. */
export function readListCache<T>(key: string): T | undefined {
  return cache.get(key) as T | undefined
}

export function writeListCache<T>(key: string, data: T): void {
  cache.set(key, data)
}

export function clearListCache(): void {
  cache.clear()
  versions.clear()
}

/**
 * Fetch through the cache with a staleness guard: if a newer load for the
 * same key started while this one was in flight, the older result is
 * reported stale and must not overwrite newer state. Successful fresh
 * results are written to the cache automatically.
 */
export async function loadListData<T>(
  key: string,
  fetcher: () => Promise<T>,
): Promise<{ data: T; stale: boolean }> {
  const version = (versions.get(key) ?? 0) + 1
  versions.set(key, version)
  const data = await fetcher()
  if (versions.get(key) !== version) {
    return { data, stale: true }
  }
  cache.set(key, data)
  return { data, stale: false }
}

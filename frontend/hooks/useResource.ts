import { DependencyList, useCallback, useEffect, useRef, useState } from 'react'

import { errorMessage } from 'lib/errors'

// The last answer for each cacheKey, kept while the site is open, so a page
// opened again shows what it had straight away instead of waiting for the
// server (each request crosses a slow connection)
const cache = new Map<string, unknown>()

// Forgets every kept answer, e.g. on logging out
export function clearResourceCache() {
  cache.clear()
}

// Something loaded from the server: the data, whether it's loading, what went
// wrong, and reload() for after a change. It loads again whenever deps
// change, and an answer that arrives after deps changed again (another week
// picked meanwhile) is ignored. load is null while there's nothing to load
// yet, e.g. no id until the router is ready.
// With a cacheKey (naming the user and what's loaded), the last answer for it
// shows at once while it loads again behind it.
export default function useResource<T>(
  load: (() => Promise<T>) | null,
  deps: DependencyList,
  cacheKey: string | null = null,
) {
  const cached = () => (cacheKey !== null && cache.has(cacheKey) ? (cache.get(cacheKey) as T) : null)
  const [data, setData] = useState<T | null>(cached)
  const [isLoading, setIsLoading] = useState(() => load !== null && cached() === null)
  const [error, setError] = useState<string | null>(null)
  // The latest load, so reload() always fetches for the current deps
  const loadRef = useRef(load)
  loadRef.current = load
  const keyRef = useRef(cacheKey)
  keyRef.current = cacheKey

  // Only the latest load's answer is kept: reloads after quick changes can
  // overlap, and an older one answering last would show stale data
  const latest = useRef(0)

  const fetchInto = useCallback(async (isWanted: () => boolean) => {
    const run = loadRef.current
    if (!run) return
    const id = ++latest.current
    const isCurrent = () => isWanted() && id === latest.current
    setIsLoading(true)
    try {
      const result = await run()
      if (!isCurrent()) return
      // The key as it is now: on a fresh page the user is often known only
      // after the load began. Still current, so it's for the same deps.
      const key = keyRef.current
      if (key !== null) cache.set(key, result)
      setData(result)
      setError(null)
    } catch (e) {
      if (isCurrent()) setError(errorMessage(e))
    } finally {
      if (isCurrent()) setIsLoading(false)
    }
  }, [])

  useEffect(() => {
    let isCurrent = true
    // Another week picked: show what was kept for it while it loads
    const key = keyRef.current
    if (key !== null && cache.has(key)) setData(cache.get(key) as T)
    fetchInto(() => isCurrent)
    return () => {
      isCurrent = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)

  const reload = useCallback(() => fetchInto(() => true), [fetchInto])

  return { data, setData, isLoading, error, setError, reload }
}

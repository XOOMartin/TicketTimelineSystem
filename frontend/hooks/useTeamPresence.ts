import { useEffect, useMemo } from 'react'

import useAuth from 'hooks/useAuth'
import useResource from 'hooks/useResource'
import * as api from 'lib/api'
import { Presence } from 'types/worklog'

// How often who's on the site is asked for again, while the page is showing
const REFRESH_MS = 10_000

// Who's on the site now and when the others last were, for the admins' Team
// activity. Its own small request, asked for every 10 seconds, so only the
// Active labels update that often, not the rest of Team activity. Nothing is
// asked for while isEnabled is false (anyone but an admin).
export default function useTeamPresence(isEnabled: boolean) {
  const { user } = useAuth()
  // Kept per viewer, so it shows at once on coming back to a dashboard
  const { data, reload } = useResource(
    isEnabled ? api.fetchPresence : null,
    [isEnabled],
    isEnabled && user ? `team-presence:${user.id}` : null,
  )

  useEffect(() => {
    if (!isEnabled) return
    const isShowing = () => document.visibilityState === 'visible'
    const poll = window.setInterval(() => isShowing() && reload(), REFRESH_MS)
    const onVisible = () => isShowing() && reload()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      window.clearInterval(poll)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [isEnabled, reload])

  // By member ID (someone never seen isn't in it); isLoaded once the first
  // answer is in, so "Not seen yet" isn't shown before it
  const byId = useMemo(() => new Map<string, Presence>((data?.members ?? []).map((p) => [p.id, p])), [data])
  return { byId, isLoaded: data !== null }
}

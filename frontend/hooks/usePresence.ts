import { useEffect } from 'react'

import useAuth from 'hooks/useAuth'
import * as api from 'lib/api'

// How often an open page says the user is on the site. The server counts
// them active for a while longer than this (user.ActiveWindow), as browsers
// slow a background tab's timers to about once a minute.
const HEARTBEAT_MS = 60_000

// Tells the server the logged-in user is on the site, for the admins' Team
// activity ("Active now", "Active 12m ago"): when a page opens or is looked
// at again, then every minute while it's open (in a background tab too), and
// when it goes away. Failures are ignored: it's said again a minute later.
export default function usePresence() {
  const { user } = useAuth()
  const userId = user?.id

  useEffect(() => {
    if (!userId) return
    const sayHere = () => {
      api.sendPresence().catch(() => {})
    }
    // Back in the tab: say so at once rather than at the next beat
    const onVisible = () => {
      if (document.visibilityState === 'visible') sayHere()
    }
    sayHere()
    // Again in a moment: on a reload, the page that went away may tell the
    // server it left after this one said it's here
    const again = window.setTimeout(sayHere, 3000)
    const beat = window.setInterval(sayHere, HEARTBEAT_MS)

    // Other tabs hear when one closes, and say they're still here
    const tabs = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('ticket-timeline-presence')
    const onOtherLeft = () => sayHere()
    tabs?.addEventListener('message', onOtherLeft)

    const onHide = () => {
      api.sendPresenceLeave()
      tabs?.postMessage('left')
    }
    // Back from the browser's back/forward cache, the page didn't load again
    const onShow = (e: PageTransitionEvent) => {
      if (e.persisted) sayHere()
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('pagehide', onHide)
    window.addEventListener('pageshow', onShow)
    return () => {
      window.clearTimeout(again)
      window.clearInterval(beat)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('pagehide', onHide)
      window.removeEventListener('pageshow', onShow)
      tabs?.close()
    }
  }, [userId])
}

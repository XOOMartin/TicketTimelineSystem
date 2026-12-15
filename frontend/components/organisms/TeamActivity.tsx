import { useEffect, useState } from 'react'
import Link from 'next/link'

import Avatar from 'components/atoms/Avatar'
import Select from 'components/atoms/Select'
import Pagination from 'components/molecules/Pagination'
import { formatShortHours, formatTimeAgo } from 'lib/dates'
import { roundLabel } from 'lib/rounds'
import { plural } from 'lib/text'
import useAuth from 'hooks/useAuth'
import usePagination from 'hooks/usePagination'
import useTeamActivity from 'hooks/useTeamActivity'
import useTeamPresence from 'hooks/useTeamPresence'
import { ActivityState, MemberActivity, WorkingOn } from 'types/worklog'

import cardStyles from 'styles/Card.module.css'
import styles from 'styles/TeamActivity.module.css'

const STATES: Record<ActivityState, { label: string; hint: string }> = {
  busy: { label: 'Busy', hint: 'Has a ticket ongoing' },
  available: { label: 'Available', hint: 'No ticket ongoing' },
}

// The orders the table can be in: by status (either first), or by name.
// Available first is the default.
const SORTS = [
  { value: 'available', label: 'Available first' },
  { value: 'busy', label: 'Busy first' },
  { value: 'name', label: 'Name A–Z' },
] as const
type Sort = (typeof SORTS)[number]['value']
const isSort = (value: string): value is Sort => SORTS.some((s) => s.value === value)

// The order this browser last chose (storage can be blocked, e.g. in a
// private window, so Available first stands then)
const SORT_KEY = 'teamActivity.sort'
const DEFAULT_SORT: Sort = 'available'
const savedSort = (): Sort => {
  try {
    const value = localStorage.getItem(SORT_KEY) ?? ''
    return isSort(value) ? value : DEFAULT_SORT
  } catch {
    return DEFAULT_SORT
  }
}

// Each status first in its own order, then by name
const byName = (a: MemberActivity, b: MemberActivity) => a.name.localeCompare(b.name)
function sortMembers(members: MemberActivity[], sort: Sort): MemberActivity[] {
  if (sort === 'name') return [...members].sort(byName)
  const first: ActivityState = sort
  return [...members].sort((a, b) => Number(b.state === first) - Number(a.state === first) || byName(a, b))
}

type Props = {
  // The person looking, whose row says "You"
  currentUserId?: string
  // Makes each ticket a link (for admins, to the member's timeline at it),
  // given the member and when they worked on it
  ticketHref?: (member: MemberActivity, on: WorkingOn, at: string | null) => string
  // Makes each name a link (for admins, to the member's timeline: their
  // tickets)
  memberHref?: (member: MemberActivity) => string
  // Shows who's on the site now and when the others last were; by default
  // to admins, on any page (the server sends it to no one else)
  showPresence?: boolean
}

// "1h 12m", or "<1m" for a timer that just started
function formatElapsed(seconds: number): string {
  return seconds < 60 ? '<1m' : formatShortHours(Math.floor(seconds / 60) / 60)
}

// The ticket and what's being done on it: the phase, and the revision if
// it's not the original work
function Ticket(props: { on: WorkingOn; isQuiet?: boolean; href?: string }) {
  const { on, isQuiet = false, href } = props
  const className = isQuiet ? `${styles.ticket} ${styles.quiet}` : styles.ticket
  const content = (
    <>
      <div className={styles.ticketLine}>
        <span className={styles.key}>{on.ticketKey}</span>
        <span className={styles.phase}>{on.phaseLabel}</span>
        {on.round > 1 && <span className={styles.round}>{roundLabel(on.round)}</span>}
      </div>
      <span className={styles.title} title={on.title}>
        {on.title}
      </span>
    </>
  )
  return href ? (
    <Link href={href} className={`${className} ${styles.ticketLink}`}>
      {content}
    </Link>
  ) : (
    <div className={className}>{content}</div>
  )
}

// Everyone on the team and whether they're busy (a ticket ongoing) or
// available: busy people first, with the ticket they're on (the one they're
// timing, else their latest ongoing one), then the available with what they
// last worked on. Updates on its own.
export default function TeamActivity(props: Props) {
  const { currentUserId, ticketHref, memberHref } = props
  const { user } = useAuth()
  const showPresence = props.showPresence ?? user?.role === 'admin'
  const { members, isLoading, error, now, elapsedOf } = useTeamActivity()

  // Refreshed on its own, more often than the rest
  const { byId: presence, isLoaded: isPresenceLoaded } = useTeamPresence(showPresence)
  const isActive = (m: MemberActivity) => presence.get(m.id)?.active ?? false

  // Read after the first render, so the server's page and the browser's match
  const [sort, setSort] = useState<Sort>(DEFAULT_SORT)
  useEffect(() => setSort(savedSort()), [])
  const sorted = members ? sortMembers(members, sort) : []
  // Five to a page to start with, like the timeline
  const pager = usePagination(sorted, 'teamActivity.pageSize')
  const changeSort = (value: string) => {
    if (!isSort(value)) return
    setSort(value)
    // A new order starts from its top
    pager.setPage(1)
    try {
      localStorage.setItem(SORT_KEY, value)
    } catch {
      // Still used for this visit, just not remembered
    }
  }

  const busy = members?.filter((m) => m.state === 'busy').length ?? 0
  const active = members?.filter(isActive).length ?? 0

  // "Active now", or when they were last on the site
  const presenceOf = (m: MemberActivity) => {
    const p = presence.get(m.id)
    if (p?.active)
      return (
        <span className={`${styles.presence} ${styles.online}`}>
          <i className={styles.presenceDot} aria-hidden />
          Active now
        </span>
      )
    if (!p) return <span className={styles.presence}>Not seen yet</span>
    return (
      <span className={styles.presence} title={new Date(p.lastSeenAt).toLocaleString()}>
        Active {formatTimeAgo(p.lastSeenAt, now)}
      </span>
    )
  }

  const workingOn = (m: MemberActivity) => {
    if (m.current) {
      // Above the ticket: timing it now, or when they last logged time on it
      const label =
        m.timer === 'running' ? (
          <span className={styles.timing}>Timing now</span>
        ) : m.timer === 'paused' ? (
          <span className={styles.timingPaused}>Timer paused</span>
        ) : m.currentAt ? (
          <span className={styles.lastLabel}>
            Last logged ·{' '}
            <span title={new Date(m.currentAt).toLocaleString()}>{formatTimeAgo(m.currentAt, now)}</span>
          </span>
        ) : null
      return (
        <div className={styles.lastLine}>
          {label}
          <Ticket on={m.current} href={ticketHref?.(m, m.current, m.currentAt)} />
        </div>
      )
    }
    if (m.last && m.lastAt) {
      return (
        <div className={styles.lastLine}>
          <span className={styles.lastLabel}>
            Last worked on · <span title={new Date(m.lastAt).toLocaleString()}>{formatTimeAgo(m.lastAt, now)}</span>
          </span>
          <Ticket on={m.last} isQuiet href={ticketHref?.(m, m.last, m.lastAt)} />
        </div>
      )
    }
    return <span className={styles.none}>Nothing logged yet</span>
  }

  return (
    <section className={`${cardStyles.card} ${styles.card}`}>
      <div className={styles.header}>
        <h2 className={styles.heading}>Team activity</h2>
        {/* One row: what the statuses mean with the sort beside it, and the
            counts at the end (wrapping on narrow screens) */}
        <div className={styles.headerRow}>
          <p className={styles.subheading}>Busy: a ticket ongoing. Available: none. Updates on its own.</p>
          {members && (
            <Select
              className={styles.sort}
              aria-label="Sort the team"
              title="Sort the team"
              value={sort}
              onChange={(e) => changeSort(e.target.value)}
              options={SORTS.map((s) => ({ value: s.value, label: `Sort: ${s.label}` }))}
            />
          )}
          {members && (
            <div className={styles.summary} aria-label="Team summary">
              <span className={`${styles.count} ${styles.busy}`}>
                <i /> {busy} busy
              </span>
              <span className={`${styles.count} ${styles.available}`}>
                <i /> {members.length - busy} available
              </span>
              {showPresence && isPresenceLoaded && (
                <span className={`${styles.count} ${styles.activeCount}`} title="On the site now">
                  <i /> {active} active
                </span>
              )}
            </div>
          )}
        </div>
      </div>

      {error && !members && <p className={styles.message}>{error}</p>}
      {isLoading && <p className={styles.message}>Loading…</p>}
      {members && members.length === 0 && <p className={styles.message}>No members yet.</p>}

      {members && members.length > 0 && (
        <table className={styles.table}>
          <thead>
            <tr>
              <th>Member</th>
              <th>Status</th>
              <th>Working on</th>
              <th className={styles.num} title="Time on the ticket they're timing now, pauses left out">
                Time on it
              </th>
              <th className={styles.num} title="Time logged today">
                Today
              </th>
              <th className={styles.num} title="Tickets they’re working on now (status Ongoing)">
                Ongoing
              </th>
            </tr>
          </thead>
          <tbody>
            {pager.pageRows.map((m) => {
              const isYou = m.id === currentUserId
              return (
                <tr key={m.id} className={isYou ? styles.you : undefined}>
                  <td className={styles.memberCell} data-label="Member">
                    <div className={styles.member}>
                      <span className={styles.avatarWrap}>
                        <Avatar name={m.name} size={34} seed={m.id} />
                        {showPresence && isActive(m) && <i className={styles.onlineDot} aria-hidden />}
                      </span>
                      <div className={styles.memberText}>
                        <span className={styles.name}>
                          {memberHref ? (
                            <Link href={memberHref(m)} className={styles.nameLink} title={`Open ${m.name}’s tickets`}>
                              {m.name}
                            </Link>
                          ) : (
                            m.name
                          )}
                          {isYou && <span className={styles.youTag}>You</span>}
                        </span>
                        <span className={styles.team}>
                          {m.team}
                          {showPresence && isPresenceLoaded && <> · {presenceOf(m)}</>}
                        </span>
                      </div>
                    </div>
                  </td>
                  <td data-label="Status">
                    <span className={`${styles.state} ${styles[m.state]}`} title={STATES[m.state].hint}>
                      <i />
                      {STATES[m.state].label}
                    </span>
                  </td>
                  <td className={styles.workingOn} data-label="Working on">
                    {workingOn(m)}
                  </td>
                  <td className={styles.num} data-label="Time on it">
                    {m.timer ? (
                      <span className={m.timer === 'running' ? styles.elapsed : styles.elapsedPaused}>
                        {formatElapsed(elapsedOf(m))}
                      </span>
                    ) : (
                      <span className={styles.none}>—</span>
                    )}
                  </td>
                  <td className={styles.num} data-label="Today">
                    {m.todayHours > 0 ? formatShortHours(m.todayHours) : <span className={styles.none}>—</span>}
                  </td>
                  <td className={styles.num} data-label="Ongoing">
                    <span className={m.ongoingTickets > 0 ? styles.ongoing : styles.none}>
                      {plural(m.ongoingTickets, 'ticket')}
                    </span>
                    {/* Tickets on hold, under it, so they aren't counted as being worked on */}
                    {(m.waitingTickets > 0 || m.blockedTickets > 0) && (
                      <span className={styles.onHold}>
                        {[
                          m.waitingTickets > 0 && `${m.waitingTickets} waiting`,
                          m.blockedTickets > 0 && `${m.blockedTickets} blocked`,
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </span>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
      {members && members.length > 0 && (
        <Pagination
          label="Team activity pages"
          noun="member"
          page={pager.page}
          pageCount={pager.pageCount}
          pageSize={pager.pageSize}
          first={pager.first}
          shownCount={pager.pageRows.length}
          total={pager.total}
          onPage={pager.setPage}
          onPageSize={pager.changePageSize}
        />
      )}
    </section>
  )
}

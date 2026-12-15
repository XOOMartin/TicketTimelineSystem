import { useEffect } from 'react'
import { useRouter } from 'next/router'

import Icon from 'components/atoms/Icon'
import LinkButton from 'components/atoms/LinkButton'
import Message from 'components/atoms/Message'
import PageLayout from 'components/layouts/PageLayout'
import WeekPicker from 'components/molecules/WeekPicker'
import TicketTimelineSheet from 'components/organisms/TicketTimelineSheet'
import useMemberWeek from 'hooks/useMemberWeek'

// One member's timeline, as they see it in My timeline, for admins to look
// at (not change). Opened from a ticket on the admin dashboard, as
// /admin/members/{id}/timeline?week=2026-11-09&ticket=BlackBox%233287: that
// week, with the ticket opened and highlighted.
export default function MemberTimeline() {
  const { query, isReady, back, push } = useRouter()
  const id = typeof query.id === 'string' ? query.id : undefined
  const queryWeek = typeof query.week === 'string' ? query.week : null
  const ticketKey = typeof query.ticket === 'string' ? query.ticket : null
  const { week, setWeek, data, isLoading, error } = useMemberWeek(id)

  useEffect(() => {
    if (isReady && queryWeek) setWeek(queryWeek)
  }, [isReady, queryWeek, setWeek])

  // Back to where the ticket was clicked (the admin dashboard, usually); a
  // page opened in a new tab has nowhere to go back to, so it goes to the
  // dashboard
  const goBack = () => (window.history.length > 1 ? back() : push('/admin'))

  const name = data?.user.name ?? 'Member'
  // The ticket is looked for once the week it was opened in has loaded, and
  // not in another week picked afterwards
  const isOpenedWeek = Boolean(data) && (!queryWeek || (week === queryWeek && data?.period.first === queryWeek))
  const focusKey = isOpenedWeek ? ticketKey : null
  const isMissing = Boolean(focusKey) && !data?.tickets.some((t) => t.ticketKey === focusKey)

  return (
    <PageLayout
      title={`${name}'s timeline`}
      heading={`${name}'s timeline`}
      subheading={data ? `${data.user.team} · their tickets and the time spent on each phase` : undefined}
      requireAdmin
      onBack={goBack}
      actions={
        <>
          <WeekPicker week={week} onChange={setWeek} />
          {id && (
            <LinkButton href={`/admin/members/${encodeURIComponent(id)}`}>
              <Icon name="dashboard" size={16} />
              Their dashboard
            </LinkButton>
          )}
        </>
      }
    >
      {error && <Message variant="error">{error}</Message>}
      {isMissing && <Message>{ticketKey} isn’t in {name}’s timeline this week.</Message>}
      {isLoading && !data ? (
        <Message>Loading…</Message>
      ) : (
        data && <TicketTimelineSheet name={name} rows={data.tickets} focusKey={focusKey} />
      )}
    </PageLayout>
  )
}

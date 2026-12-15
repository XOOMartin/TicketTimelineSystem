import { useEffect } from 'react'

import useAuth from 'hooks/useAuth'
import useMutation from 'hooks/useMutation'
import useOptions from 'hooks/useOptions'
import useResource from 'hooks/useResource'
import useTimer from 'hooks/useTimer'
import useWeek, { ALL_WEEKS } from 'hooks/useWeek'
import * as api from 'lib/api'
import { formatShortHours, toDay } from 'lib/dates'
import { latestRound, roundLabel, roundPhaseHours } from 'lib/rounds'
import { ParentRef, parentLabelOf, ticketKeyOf } from 'lib/tickets'
import { CellChange, CheckInInput, OutcomeInput, TicketRow, TicketWorkInput } from 'types/worklog'

type Options = {
  // Start on every ticket (ALL_WEEKS) rather than this week's; picking a
  // week then filters to it
  allWeeks?: boolean
}

export default function useMyWeek(options: Options = {}) {
  const { allWeeks = false } = options
  const { typeLabel } = useOptions()
  const [week, setWeek] = useWeek(allWeeks ? ALL_WEEKS : undefined)
  const { user } = useAuth()
  // Kept per user and week: going between My dashboard, My timeline and My
  // check-ins shows the week at once, then refreshes it
  const { data, isLoading, error, setError, reload } = useResource(
    () => api.fetchMyWeek(week),
    [week],
    user ? `my-week:${user.id}:${week}` : null,
  )
  // Runs a change, confirms it (a notice for a toast), then reloads so the
  // ticket summary is recomputed. Re-throws so the form can keep its input.
  // Check-in forms and deletes close once saved and reload behind them; the
  // timeline's own edits (cells, steps, parents) wait, as they show the result.
  const { mutate, notice, clearNotice } = useMutation(reload, setError)

  // Time logged by ending a timer shows up straight away
  const { loggedCount, ended, refresh: refreshTimer } = useTimer()
  // (reload is stable, so this runs only when a timer logged time)
  useEffect(() => {
    if (loggedCount > 0) reload()
  }, [loggedCount, reload])

  const create = (input: TicketWorkInput) => {
    const hours = Object.values(input.phaseHours).reduce((sum, h) => sum + h, 0)
    return mutate(() => api.createCheckIns(input), `Logged ${formatShortHours(hours)} on ${ticketKeyOf(input)}`)
  }
  // A ticket put in the table with no time yet; a SPinno one can go under a
  // parent ticket (its number and repo) straight away
  const addTicket = (
    id: { project: string; repo?: string; ticket: string },
    title: string,
    parent = '',
    type = '',
    parentRepo = '',
  ) =>
    mutate(() => api.addTicket(id, title, parent, type, parentRepo), `Added ${ticketKeyOf(id)} to your timeline`, {
      waitForReload: true,
    })
  // Changes a SPinno ticket's type; its steps start over in the new type's
  const setType = (row: TicketRow, type: string) =>
    mutate(() => api.setType(row, type), `${row.ticketKey}: now ${typeLabel(row.repo, type)}`, { waitForReload: true })
  const correct = (input: TicketWorkInput) =>
    mutate(() => api.setTicketTotals(input), `Saved changes to ${ticketKeyOf(input)}`)
  // Moves a child under a parent ticket, or none (a parent made by dragging
  // becomes a child again)
  const setParent = (row: TicketRow, to: ParentRef) =>
    mutate(
      () => api.setParent(row, to),
      to.parent ? `${row.ticketKey}: now under parent ${parentLabelOf(to)}` : `${row.ticketKey}: no parent`,
      { waitForReload: true },
    )
  // Makes a child ticket a parent (dragged out of any parent)
  const makeParent = (row: TicketRow) => mutate(() => api.makeParent(row), `${row.ticketKey} is a parent ticket now`, { waitForReload: true })
  // Makes a parent made by dragging a child again
  const makeChild = (row: TicketRow) => mutate(() => api.makeChild(row), `${row.ticketKey} is a child ticket again`, { waitForReload: true })
  // Makes a child ticket a parent by dropping another child on it: it
  // becomes a parent (made by dragging, so it can be a child again), then the
  // child goes under it. If the move fails, it's a child again.
  const makeParentOf = (parent: TicketRow, child: TicketRow) =>
    mutate(async () => {
      await api.makeParent(parent)
      try {
        await api.setParent(child, { parent: parent.ticket, parentRepo: parent.repo })
      } catch (e) {
        await api.makeChild(parent).catch(() => {})
        throw e
      }
    }, `${parent.ticketKey} is a parent ticket now, with ${child.ticketKey} under it`, { waitForReload: true })
  // Saves one cell edited in the table, keeping everything else on the ticket
  // as it is: a phase's time in one round, or the title or status
  const saveCell = (row: TicketRow, change: CellChange) => {
    // Moving it under another parent (or none) touches nothing else
    if ('parent' in change) return setParent(row, change)
    const round = 'round' in change ? change.round : latestRound(row)
    const phaseHours = { ...roundPhaseHours(row, round) }
    if ('phase' in change) {
      if (change.minutes > 0) phaseHours[change.phase] = change.minutes / 60
      else delete phaseHours[change.phase]
    }
    const status = 'status' in change ? change.status : row.status
    const what = 'phase' in change ? `${roundLabel(round)} time` : 'title' in change ? 'title' : 'status'
    return mutate(
      () =>
        api.setTicketTotals({
          project: row.project,
          repo: row.repo,
          ticket: row.ticket,
          title: 'title' in change ? change.title : row.title,
          round,
          status,
          note: row.note,
          workedAt: new Date().toISOString(),
          phaseHours,
          startDate: row.startDate,
          // Marking it done ends it today, as in the Edit form
          endDate: status === 'done' && !row.endDate ? toDay(new Date()) : row.endDate,
        }),
      `${row.ticketKey}: ${what} saved`,
      // The cell shows its saved value as it closes
      { waitForReload: true },
    )
  }
  const update = (id: string, input: CheckInInput) =>
    mutate(() => api.updateCheckIn(id, input), `Check-in on ${ticketKeyOf(input)} updated`)
  const remove = (id: string) => mutate(() => api.deleteCheckIn(id), 'Check-in deleted')
  const setStep = (row: TicketRow, step: string, label: string) =>
    mutate(() => api.setStep(row, step, row.stepRound), `${row.ticketKey}: on to ${label}`, { waitForReload: true })
  // With stopTimer, the step's timer ends in the same request
  const recordOutcome = (row: TicketRow, input: OutcomeInput, message: string) =>
    mutate(
      async () => {
        try {
          const res = await api.recordOutcome(row, input)
          if (input.stopTimer) ended(res.stopped)
        } catch (e) {
          // The timer may have ended before the result was refused
          if (input.stopTimer) refreshTimer()
          throw e
        }
      },
      `${row.ticketKey}: ${message}`,
      { waitForReload: true },
    )
  const removeTicket = (row: TicketRow) => mutate(() => api.deleteTicket(row), `Deleted ${row.ticketKey}`)
  // Deletes one round (e.g. a review-back logged or started by mistake): its
  // time, or the review-back itself if it has none yet. The ticket's other
  // rounds and details stay as they are.
  const removeRound = (row: TicketRow, round: number) =>
    mutate(() => api.deleteRound(row, round), `Deleted ${roundLabel(round)} of ${row.ticketKey}`)

  return {
    week,
    setWeek,
    data,
    isLoading,
    error,
    notice,
    clearNotice,
    create,
    addTicket,
    setParent,
    makeParent,
    makeChild,
    makeParentOf,
    setType,
    correct,
    saveCell,
    update,
    remove,
    removeTicket,
    removeRound,
    setStep,
    recordOutcome,
    exportUrl: api.exportUrl(week),
  }
}

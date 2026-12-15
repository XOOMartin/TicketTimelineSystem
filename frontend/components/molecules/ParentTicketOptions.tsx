import { parentInputOf, repoShort } from 'lib/tickets'
import { TicketRow } from 'types/worklog'

type Props = {
  // What a parent box's list attribute points at
  id: string
  tickets: TicketRow[]
}

// The parent tickets suggested in a parent box: a spec's number ("120"),
// another repo's with its repo ("web#130"), each with its title beside it.
export default function ParentTicketOptions(props: Props) {
  const { id, tickets } = props

  return (
    <datalist id={id}>
      {tickets.map((t) => (
        <option key={t.ticketKey} value={parentInputOf({ parent: t.ticket, parentRepo: t.repo })}>
          {t.repo === 'spec' ? t.title : `${repoShort(t.repo)} · ${t.title}`}
        </option>
      ))}
    </datalist>
  )
}

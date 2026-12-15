import { Options, TicketRow } from 'types/worklog'

export type TicketId = { project: string; repo?: string; ticket: string }

// A ticket's key, as the server writes it: "BlackBox#3221", or
// "SPinno/web#120" for a repo's ticket (each repo numbers its own)
export const ticketKeyOf = ({ project, repo, ticket }: TicketId) =>
  repo ? `${project}/${repo}#${ticket}` : `${project}#${ticket}`

// What a ticket number box keeps of what was typed or picked: the part after
// the last "#" (so a suggestion like "SPinno/spec#45" gives 45), digits only
export const ticketDigits = (value: string) => value.slice(value.lastIndexOf('#') + 1).replace(/\D/g, '')

// What a ticket number box was given: "3221", "#3221", or a suggestion like
// "SPinno/web#120", which also says the project and repo. A prefix that
// isn't a known project is ignored.
export function parseTicketInput(
  value: string,
  current: { project: string; repo?: string },
  options: Options | null | undefined,
): Required<TicketId> {
  let project = current.project
  let repo = current.repo ?? ''
  const hash = value.lastIndexOf('#')
  if (hash > 0) {
    const [prefix, prefixRepo = ''] = value.slice(0, hash).split('/')
    const known = [current.project, ...(options?.projects ?? [])].find(
      (p) => p.toLowerCase() === prefix.toLowerCase(),
    )
    if (known) {
      project = known
      repo = reposOf(options, known).some((r) => r.value === prefixRepo) ? prefixRepo : ''
    }
  }
  return { project, repo, ticket: ticketDigits(value) }
}

export const isTicketNumber = (value: string) => /^\d+$/.test(value)

// The repos whose tickets can be parents (and sit under one)
const PARENT_REPOS = ['spec', 'backend', 'web']

// A parent ticket as a parent box or a move gives it: its number ('' for
// none) and repo ('spec', 'backend' or 'web'; '' with no number)
export type ParentRef = { parent: string; parentRepo: string }

// What a parent box was given: "120" or "#120" (a spec, as only a spec could
// be a parent at first), or with its repo, "web#130", "Web #130" or a
// suggestion "SPinno/web#130". The number is checked with isTicketNumber.
export function parseParentInput(value: string): ParentRef {
  const hash = value.lastIndexOf('#')
  const parent = value.slice(hash + 1).trim()
  const prefix = hash >= 0 ? (value.slice(0, hash).split('/').pop() ?? '').trim().toLowerCase() : ''
  return { parent, parentRepo: parent ? (PARENT_REPOS.includes(prefix) ? prefix : 'spec') : '' }
}

// What a parent box shows for a ticket's parent: a spec's number alone ("120"),
// another repo's with it ("web#130"); '' for none
export const parentInputOf = ({ parent, parentRepo }: Partial<ParentRef>) =>
  !parent ? '' : !parentRepo || parentRepo === 'spec' ? parent : `${parentRepo}#${parent}`

// A parent as the table and messages name it: "#120" for a spec, "Web #130"
// for another repo's
export const parentLabelOf = ({ parent, parentRepo }: Partial<ParentRef>) =>
  !parentRepo || parentRepo === 'spec' ? `#${parent ?? ''}` : `${repoShort(parentRepo)} #${parent ?? ''}`

// The key of the ticket a row sits under (a spec when no repo is given, as in
// reports saved when only a spec could be a parent)
export const parentKeyOf = (t: Pick<TicketRow, 'project' | 'parent' | 'parentRepo'>) =>
  ticketKeyOf({ project: t.project, repo: t.parentRepo || 'spec', ticket: t.parent })

// Whether a row already sits under the parent given ('' for none)
export const isUnderParent = (t: Pick<TicketRow, 'parent' | 'parentRepo'>, to: ParentRef) =>
  (t.parent ?? '') === to.parent && (!to.parent || (t.parentRepo || 'spec') === (to.parentRepo || 'spec'))

// Whether two describe the same ticket
export const sameTicket = (a: TicketId, b: TicketId) =>
  a.project === b.project && (a.repo ?? '') === (b.repo ?? '') && a.ticket === b.ticket

// The project's repos (SPinno's spec, backend and web); none for BlackBox
export const reposOf = (options: Options | null | undefined, project: string) => options?.repos?.[project] ?? []

// A repo's short name for chips in the table, e.g. "Backend"
export const repoShort = (repo: string) => ({ spec: 'Spec', backend: 'Backend', web: 'Web' })[repo] ?? repo

// A parent ticket: a SPinno ticket with no type, either a spec (added as a
// parent, or made one by dragging) or a backend or web ticket made one by
// dragging. Tickets go under it, and its time is theirs. (A backend or web
// ticket just entered has no type yet either, but isn't made a parent.)
export const isParentTicket = (t: Pick<TicketRow, 'repo' | 'type' | 'madeParent'>) =>
  hasParentRepo(t) && !t.type && (t.repo === 'spec' || Boolean(t.madeParent))

// The parent tickets a ticket in project can be put under (never itself)
export const parentCandidates = (rows: TicketRow[], project: string, exceptKey?: string) =>
  rows.filter((t) => t.project === project && isParentTicket(t) && t.ticketKey !== exceptKey)

// Whether the row's ticket can sit under a parent ticket, or be one: any
// SPinno repo's (a bug under its spec, a spec under a bigger spec, a ticket
// under a web ticket)
export const hasParentRepo = (row: Pick<TicketRow, 'repo'>) => PARENT_REPOS.includes(row.repo ?? '')

// A member's timeline as an admin sees it, in the week given, opened at a
// ticket when given
export function memberTimelineHref(userId: string, week: string, ticketKey?: string): string {
  const query = new URLSearchParams({ week })
  if (ticketKey) query.set('ticket', ticketKey)
  return `/admin/members/${encodeURIComponent(userId)}/timeline?${query}`
}

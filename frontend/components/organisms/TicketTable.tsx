import { Fragment } from 'react'
import Link from 'next/link'

import Badge from 'components/atoms/Badge'
import Pagination from 'components/molecules/Pagination'
import PhaseTimeline from 'components/molecules/PhaseTimeline'
import useOptions from 'hooks/useOptions'
import usePagination from 'hooks/usePagination'
import { formatDateTime, formatShortHours } from 'lib/dates'
import { TicketRow } from 'types/worklog'

import styles from 'styles/Table.module.css'

type Props = {
  rows: TicketRow[]
  periodLabel: string // e.g. "This week"
  showAssignees?: boolean
  // Links each assignee to their timeline at the ticket (given their user
  // ID), and the ticket to its first assignee's
  assigneeHref?: (row: TicketRow, userId: string) => string
}

export default function TicketTable(props: Props) {
  const { rows, periodLabel, showAssignees = false, assigneeHref } = props
  const { options, phaseLabel, statusLabel } = useOptions()
  // Five to a page to start with, like the timeline
  const pager = usePagination(rows, 'ticketTable.pageSize')

  if (rows.length === 0) {
    return <div className={`${styles.wrap} ${styles.empty}`}>No tickets were worked on in this period.</div>
  }

  return (
    <div className={styles.framed}>
      <div className={styles.scroll}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th>Ticket</th>
              <th>Title</th>
              {showAssignees && <th>Assignees</th>}
              <th>Task</th>
              <th>Status</th>
              <th className={styles.num}>{periodLabel}</th>
              <th className={styles.num}>Total</th>
              <th>Phases</th>
              <th className={styles.num} title="Times a review sent the ticket back">
                Revisions
              </th>
              <th>Last update</th>
              <th>Notes</th>
            </tr>
          </thead>
          <tbody>
            {pager.pageRows.map((t) => {
              // Reports saved before assignee IDs were kept have none: no links
              const ids = assigneeHref ? (t.assigneeIds ?? []) : []
              const firstId = ids[0]
              return (
                <tr key={t.ticketKey}>
                  <td className={styles.key}>
                    {firstId && assigneeHref ? (
                      <Link
                        href={assigneeHref(t, firstId)}
                        className={styles.link}
                        title={`Open in ${t.assignees[0]}’s timeline`}
                      >
                        {t.ticketKey}
                      </Link>
                    ) : (
                      t.ticketKey
                    )}
                  </td>
                  <td>{t.title}</td>
                  {showAssignees && (
                    <td className={styles.names}>
                      {t.assignees.map((name, i) => (
                        <Fragment key={ids[i] ?? `${name}-${i}`}>
                          {i > 0 && ', '}
                          {ids[i] && assigneeHref ? (
                            <Link href={assigneeHref(t, ids[i])} className={styles.link} title={`Open in ${name}’s timeline`}>
                              {name}
                            </Link>
                          ) : (
                            name
                          )}
                        </Fragment>
                      ))}
                    </td>
                  )}
                  <td className={styles.task}>{phaseLabel(t.phase)}</td>
                  <td>
                    <Badge value={t.status}>{statusLabel(t.status)}</Badge>
                  </td>
                  <td className={styles.num}>{formatShortHours(t.periodHours)}</td>
                  <td className={styles.num}>{formatShortHours(t.totalHours)}</td>
                  <td>
                    <PhaseTimeline phases={options?.phases ?? []} hours={t.phaseHours} />
                  </td>
                  <td className={styles.num}>{t.reviewBacks}</td>
                  <td className={styles.nowrap}>{formatDateTime(t.lastUpdate)}</td>
                  <td className={styles.muted}>{t.note}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <Pagination
        label="Ticket pages"
        noun="ticket"
        page={pager.page}
        pageCount={pager.pageCount}
        pageSize={pager.pageSize}
        first={pager.first}
        shownCount={pager.pageRows.length}
        total={pager.total}
        onPage={pager.setPage}
        onPageSize={pager.changePageSize}
      />
    </div>
  )
}

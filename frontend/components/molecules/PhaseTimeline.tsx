import { formatShortHours } from 'lib/dates'
import { PHASE_COLORS } from 'lib/colors'
import { PhaseOption } from 'types/worklog'

import styles from 'styles/PhaseTimeline.module.css'

// Shorter still than the built-in phases' short names, so the timeline fits
// in a table cell; a phase renamed or added uses its short name
const SHORT: Record<string, string> = {
  investigation: 'Inv',
  confirmation: 'Conf',
  planning: 'Plan',
  coding: 'Code',
  testing: 'Test',
  review: 'Rev',
}

const DEFAULT_SHORT: Record<string, string> = {
  investigation: 'Spec',
  confirmation: 'Confirm',
  planning: 'Planning',
  coding: 'Coding',
  testing: 'Testing',
  review: 'Review',
}

const abbreviation = (p: PhaseOption) =>
  SHORT[p.value] && (!p.shortLabel || p.shortLabel === DEFAULT_SHORT[p.value]) ? SHORT[p.value] : p.shortLabel || p.label

type Props = {
  phases: PhaseOption[] // in workflow order
  hours: Record<string, number>
}

// A stacked bar of the hours spent in each phase of a ticket.
export default function PhaseTimeline(props: Props) {
  const { phases, hours } = props

  const worked = phases.filter((p) => (hours[p.value] ?? 0) > 0)
  const total = worked.reduce((sum, p) => sum + hours[p.value], 0)
  if (total === 0) return null

  return (
    <div className={styles.timeline}>
      <div className={styles.bar} role="img" aria-label={worked.map((p) => `${p.label} ${formatShortHours(hours[p.value])}`).join(', ')}>
        {worked.map((p) => (
          <span
            key={p.value}
            className={styles.segment}
            style={{ width: `${(hours[p.value] / total) * 100}%`, background: PHASE_COLORS[p.value] ?? p.color }}
            title={`${p.label}: ${formatShortHours(hours[p.value])}`}
          />
        ))}
      </div>
      <div className={styles.legend}>
        {worked.map((p) => (
          <span key={p.value}>
            <i className={styles.dot} style={{ background: PHASE_COLORS[p.value] ?? p.color }} />
            {abbreviation(p)} {formatShortHours(hours[p.value])}
          </span>
        ))}
      </div>
    </div>
  )
}

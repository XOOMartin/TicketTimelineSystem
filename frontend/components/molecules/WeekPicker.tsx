import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import { ALL_WEEKS } from 'hooks/useWeek'
import { addDays, formatDay, mondayOf, today } from 'lib/dates'

import styles from 'styles/WeekPicker.module.css'

type Props = {
  week: string // the Monday, or ALL_WEEKS
  onChange: (week: string) => void
  // Adds All weeks, for no week picked (week is ALL_WEEKS then)
  allowAll?: boolean
}

export default function WeekPicker(props: Props) {
  const { week, onChange, allowAll = false } = props

  const thisWeek = mondayOf(today())

  if (allowAll && week === ALL_WEEKS) {
    return (
      <div className={styles.picker}>
        <span className={styles.label}>All weeks</span>
        <Button size="sm" onClick={() => onChange(thisWeek)} title="Show only the tickets worked this week">
          This week
        </Button>
      </div>
    )
  }

  return (
    <div className={styles.picker}>
      <Button variant="ghost" size="icon" onClick={() => onChange(addDays(week, -7))} aria-label="Previous week">
        <Icon name="chevronLeft" />
      </Button>
      <span className={styles.label}>
        {formatDay(week)} – {formatDay(addDays(week, 6))}
      </span>
      <Button
        variant="ghost"
        size="icon"
        onClick={() => onChange(addDays(week, 7))}
        disabled={week >= thisWeek}
        aria-label="Next week"
      >
        <Icon name="chevronRight" />
      </Button>
      {week !== thisWeek && (
        <Button size="sm" onClick={() => onChange(thisWeek)}>
          This week
        </Button>
      )}
      {allowAll && (
        <Button size="sm" onClick={() => onChange(ALL_WEEKS)} title="Show every ticket, whatever week it was worked">
          All weeks
        </Button>
      )}
    </div>
  )
}

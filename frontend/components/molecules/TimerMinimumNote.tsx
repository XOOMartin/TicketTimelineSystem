import Icon from 'components/atoms/Icon'
import { useTimerElapsed } from 'hooks/useTimer'

import styles from 'styles/TicketProgress.module.css'

// Under the running timer until it has run a minute: ending it sooner
// records nothing. On its own, like TimerClock, so only this redraws.
export default function TimerMinimumNote() {
  if (useTimerElapsed() >= 60_000) return null

  return (
    <p className={styles.minimumNote} role="note">
      <Icon name="clock" size={14} />
      <span>
        <strong>Minimum time is 1 minute.</strong> Ending the timer sooner records nothing.
      </span>
    </p>
  )
}

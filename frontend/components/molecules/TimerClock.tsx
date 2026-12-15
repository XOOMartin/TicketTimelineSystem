import { useTimerElapsed } from 'hooks/useTimer'
import { formatClock } from 'lib/dates'

// The running timer's time so far, e.g. 0:12:05. On its own, so only this
// text redraws every second, not the form it sits in.
export default function TimerClock() {
  return <>{formatClock(useTimerElapsed())}</>
}

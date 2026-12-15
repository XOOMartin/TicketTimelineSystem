import { useState } from 'react'

import { mondayOf, today } from 'lib/dates'

// The week value for no week picked: every ticket, whatever week it was in
export const ALL_WEEKS = 'all'

// The week a page shows, by its Monday (or ALL_WEEKS): this week to start
// with, unless the page starts elsewhere.
export default function useWeek(initial?: string) {
  return useState(() => initial ?? mondayOf(today()))
}

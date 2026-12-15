import { useCallback, useEffect, useState } from 'react'

import { fetchOptions } from 'lib/api'
import { setPhaseColors } from 'lib/colors'
import { setPhaseNames } from 'lib/phases'
import { Options } from 'types/worklog'

// The choices rarely change while the app runs, so every caller shares one
// request. An admin changing a ticket type's steps (Maintenance) fetches
// them again with refreshOptions.
let cached: Promise<Options> | null = null

// The options, with the phases' names and colours put in use everywhere
const loadOptions = () =>
  fetchOptions().then((o) => {
    setPhaseNames(o.phases)
    setPhaseColors(o.phases)
    return o
  })
const listeners = new Set<(o: Options) => void>()

// Fetches the options again, and gives every page showing them the new ones
export function refreshOptions() {
  cached = loadOptions().catch((e) => {
    cached = null
    throw e
  })
  cached.then((o) => listeners.forEach((listen) => listen(o))).catch(() => {})
}

export default function useOptions() {
  const [options, setOptions] = useState<Options | null>(null)

  useEffect(() => {
    cached ??= loadOptions().catch((e) => {
      cached = null // retry on the next mount
      throw e
    })
    let isCurrent = true
    cached.then((o) => isCurrent && setOptions(o)).catch(() => {})
    listeners.add(setOptions)
    return () => {
      isCurrent = false
      listeners.delete(setOptions)
    }
  }, [])

  // Stable until the options load, so hooks that build on them (the timer's)
  // don't change on every render
  const phaseLabel = useCallback(
    (value: string) => options?.phases.find((p) => p.value === value)?.label ?? value,
    [options],
  )
  const statusLabel = useCallback(
    (value: string) => options?.statuses.find((s) => s.value === value)?.label ?? value,
    [options],
  )
  // A SPinno ticket's type, as the forms name it
  const typeLabel = useCallback(
    (repo: string, type: string) => options?.ticketTypes[repo]?.find((t) => t.value === type)?.label ?? type,
    [options],
  )

  return { options, phaseLabel, statusLabel, typeLabel }
}

import * as api from 'lib/api'
import useAuth from 'hooks/useAuth'
import useMutation from 'hooks/useMutation'
import { refreshOptions } from 'hooks/useOptions'
import useResource from 'hooks/useResource'
import { PhaseOption } from 'types/worklog'

// Maintenance: the table's phase columns, and saving or resetting them. A
// change also fetches the options again, so this browser's table and forms
// use the new phases at once; other people's pick them up when they reload.
export default function usePhaseSettings() {
  const { user } = useAuth()
  const { data, isLoading, error, setError, reload } = useResource(
    api.fetchPhaseSettings,
    [],
    user ? `phase-settings:${user.id}` : null,
  )
  const afterChange = async () => {
    refreshOptions()
    await reload()
  }
  const { mutate, notice, clearNotice } = useMutation(afterChange, setError)

  const save = (phases: PhaseOption[]) =>
    mutate(() => api.savePhaseSettings(phases), 'Saved the phases', { waitForReload: true })
  const reset = () =>
    mutate(() => api.resetPhaseSettings(), 'The phases are back to the built-in six', { waitForReload: true })

  return { data, isLoading, error, notice, clearNotice, save, reset }
}

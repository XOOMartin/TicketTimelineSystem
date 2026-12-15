import * as api from 'lib/api'
import useAuth from 'hooks/useAuth'
import useMutation from 'hooks/useMutation'
import { refreshOptions } from 'hooks/useOptions'
import useResource from 'hooks/useResource'
import { BLACKBOX } from 'lib/phases'
import { TicketTypeInput, TypeWorkflow, WorkflowInput } from 'types/worklog'

// Maintenance: each SPinno ticket type's steps, and saving or resetting
// them. A change also fetches the options again, so this browser's forms use
// the new steps at once; other people's pick them up when they reload.
export default function useWorkflows() {
  const { user } = useAuth()
  const { data, isLoading, error, setError, reload } = useResource(
    api.fetchWorkflows,
    [],
    user ? `workflows:${user.id}` : null,
  )
  const afterChange = async () => {
    refreshOptions()
    await reload()
  }
  const { mutate, notice, clearNotice } = useMutation(afterChange, setError)

  // Its steps and the phases it uses, together
  const save = (t: TypeWorkflow, input: WorkflowInput) =>
    mutate(() => api.saveWorkflow(t.type, input), `Saved ${t.label}`, { waitForReload: true })
  // BlackBox's steps are its phases: only which it uses
  const saveBlackBox = (phases: string[]) =>
    mutate(() => api.saveWorkflow(BLACKBOX, { first: [], again: [], phases }), 'Saved BlackBox’s phases', {
      waitForReload: true,
    })
  const reset = (t: TypeWorkflow) =>
    mutate(() => api.resetWorkflow(t.type), `${t.label} is back to its built-in steps`, { waitForReload: true })

  // Resolves to the new type, to show it
  const createType = async (input: TicketTypeInput) => {
    let created: TypeWorkflow | null = null
    await mutate(
      async () => {
        created = await api.createTicketType(input)
      },
      `Added the ${input.label.trim()} ticket type`,
      { waitForReload: true },
    )
    return created as TypeWorkflow | null
  }
  const updateType = (t: TypeWorkflow, input: TicketTypeInput) =>
    mutate(() => api.updateTicketType(t.type, input), `Saved ${input.label.trim()}`, { waitForReload: true })
  const deleteType = (t: TypeWorkflow) =>
    mutate(() => api.deleteTicketType(t.type), `Deleted the ${t.label} ticket type`, { waitForReload: true })

  return { data, isLoading, error, notice, clearNotice, save, saveBlackBox, reset, createType, updateType, deleteType }
}

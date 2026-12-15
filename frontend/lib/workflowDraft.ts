import { FlowStep, Workflow, WorkflowInput } from 'types/worklog'

// A ticket type's steps being changed in Maintenance, before they're saved.
// The server checks the same things again when they are.

export type Round = 'first' | 'again'

// phases: the ones the type uses now
export const toDraft = (w: Workflow, phases?: string[]): WorkflowInput => ({ first: w.first, again: w.again, phases })

export const isSameDraft = (a: WorkflowInput, b: WorkflowInput) => JSON.stringify(a) === JSON.stringify(b)

// A key no other step of the round has. Keys tie a ticket to its step, so
// a step keeps its key when renamed; a new one gets the next free step_N.
function freeKey(steps: FlowStep[]) {
  const taken = new Set(steps.map((s) => s.key))
  let n = steps.length + 1
  while (taken.has(`step_${n}`)) n++
  return `step_${n}`
}

export const newStep = (steps: FlowStep[], phase: string): FlowStep => ({
  key: freeKey(steps),
  label: '',
  who: 'You',
  kind: 'work',
  phase,
  hint: '',
  changesTo: '',
  changesNewRound: false,
  changesRestart: false,
  approveLabel: '',
})

// Without the step; a review that went back to it can then only be approved
export const removeStep = (steps: FlowStep[], index: number): FlowStep[] => {
  const gone = steps[index].key
  return steps
    .filter((_, i) => i !== index)
    .map((s) => (s.changesTo === gone ? { ...s, changesTo: '' } : s))
}

export const moveStep = (steps: FlowStep[], index: number, by: -1 | 1): FlowStep[] => {
  const to = index + by
  if (to < 0 || to >= steps.length) return steps
  const moved = [...steps]
  ;[moved[index], moved[to]] = [moved[to], moved[index]]
  return moved
}

export type Problems = {
  // Per step, by its place in the round
  first: (string | undefined)[]
  again: (string | undefined)[]
  // About the whole workflow
  general?: string
}

// used: the phases the type uses, and each phase's name, to check each
// step's time goes in one of them
type PhaseCheck = { used: string[]; nameOf: (phase: string) => string }

function roundProblems(steps: FlowStep[], hasAgain: boolean, phases?: PhaseCheck) {
  return steps.map((s, i) => {
    const before = steps.slice(0, i).map((e) => e.key)
    if (!s.label.trim()) return 'Give this step a name.'
    if (phases && s.kind !== 'action' && !phases.used.includes(s.phase)) {
      return `Its time goes in “${phases.nameOf(s.phase)}”, which is off for this type. Pick another “Time goes in”, or switch it on above.`
    }
    if (s.kind !== 'review') return undefined
    if (s.changesTo && !before.includes(s.changesTo)) {
      return '“Changes requested” goes back to a step that’s no longer before it. Pick another.'
    }
    if (s.changesNewRound && !hasAgain) {
      return '“Changes requested” starts a review-back, but there are no review-back steps. Add some below.'
    }
    return undefined
  })
}

export function problemsOf(draft: WorkflowInput, nameOf: (phase: string) => string = (p) => p): Problems {
  const hasAgain = draft.again.length > 0
  const phases = draft.phases ? { used: draft.phases, nameOf } : undefined
  return {
    first: roundProblems(draft.first, hasAgain, phases),
    again: roundProblems(draft.again, hasAgain, phases),
    general:
      draft.first.length === 0
        ? 'The original work needs at least one step.'
        : draft.phases?.length === 0
          ? 'Switch on at least one phase for this type.'
          : undefined,
  }
}

export const hasProblems = (p: Problems) => Boolean(p.general) || [...p.first, ...p.again].some(Boolean)

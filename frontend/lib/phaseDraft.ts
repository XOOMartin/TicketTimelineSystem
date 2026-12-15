import { PhaseOption } from 'types/worklog'

// The phase columns being changed in Maintenance, before they're saved. The
// server checks the same things again when they are.

// A phase added here and not saved yet: it gets its key when saved
export type DraftPhase = PhaseOption & { isNew?: boolean }

const PALETTE = ['#3db9c1', '#f5c451', '#f46b6b', '#7b61ff', '#2563d9', '#0f8a57', '#c42a66', '#b35c0b']

// hiddenFor: the types that don't use it (adding for one type: all others)
export const newPhase = (phases: DraftPhase[], hiddenFor: string[] = []): DraftPhase => ({
  value: `new_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`,
  label: '',
  shortLabel: '',
  hint: '',
  color: PALETTE[phases.filter((p) => !p.builtIn).length % PALETTE.length],
  builtIn: false,
  hiddenFor,
  isNew: true,
})

// A key from the name, e.g. "Deploy to staging" → deploy_to_staging, not
// taken by another phase. Keys tie logged time to its column, so a saved
// phase keeps its key when renamed.
function keyFor(label: string, taken: Set<string>) {
  const slug = label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^[^a-z]+|_+$/g, '')
    .slice(0, 30)
  const base = slug || 'phase'
  let key = base
  for (let n = 2; taken.has(key); n++) key = `${base}_${n}`
  return key
}

// What's sent to save: new phases get their keys
export function toSaved(phases: DraftPhase[]): PhaseOption[] {
  const taken = new Set(phases.filter((p) => !p.isNew).map((p) => p.value))
  return phases.map(({ isNew, ...p }) => {
    if (!isNew) return p
    const value = keyFor(p.label, taken)
    taken.add(value)
    return { ...p, value }
  })
}

export const isSamePhases = (a: DraftPhase[], b: DraftPhase[]) => JSON.stringify(a) === JSON.stringify(b)

export const MAX_SHORT = 16
export const MAX_PHASES = 16

// What's wrong with each phase, by its place. owners: every type's key and
// 'blackbox', to spot a phase no one uses.
export function phaseProblems(phases: DraftPhase[], owners: string[] = []): (string | undefined)[] {
  const names = phases.map((p) => p.label.trim().toLowerCase())
  return phases.map((p, i) => {
    if (!names[i]) return 'Give this phase a name.'
    if (names.indexOf(names[i]) !== i) return 'Another phase has this name.'
    if (owners.length > 0 && owners.every((o) => p.hiddenFor.includes(o))) {
      return 'No ticket type uses this phase. Turn it on for one, or remove it.'
    }
    if ((p.shortLabel.trim() || p.label.trim()).length > MAX_SHORT) {
      return `The short name can be at most ${MAX_SHORT} characters. Shorten it, or the name.`
    }
    return undefined
  })
}

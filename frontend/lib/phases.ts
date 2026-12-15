import { Options, PhaseOption } from 'types/worklog'

// Short phase names for tight spaces such as table headers and the progress
// steps; the full sheet name shows on hover. The built-in names until the
// options arrive, then the names admins gave them (setPhaseNames).
const SHORT: Record<string, string> = {
  investigation: 'Spec',
  confirmation: 'Confirm',
  planning: 'Planning',
  coding: 'Coding',
  testing: 'Testing',
  review: 'Review',
}

export function setPhaseNames(phases: PhaseOption[]) {
  for (const p of phases) SHORT[p.value] = p.shortLabel || p.label
}

export const shortPhase = (value: string, label: string) => SHORT[value] ?? label

// BlackBox tickets, which have no type, where phases name who uses them
export const BLACKBOX = 'blackbox'

// Whose phases a ticket uses: its type's, BlackBox's, or (a SPinno ticket
// with no type picked) its repo's first type's. null for a parent ticket,
// whose time is its tickets': every phase.
export function phaseOwnerOf(
  ticket: { project: string; repo?: string; type?: string },
  options: Options | null,
  isParent = false,
): string | null {
  if (isParent) return null
  if (ticket.type) return ticket.type
  if (ticket.project === 'BlackBox') return BLACKBOX
  return (ticket.repo && options?.ticketTypes[ticket.repo]?.[0]?.value) || null
}

// Whether tickets of owner (a type, BLACKBOX, or null for every phase) use it
export const usesPhase = (phase: PhaseOption | undefined, owner: string | null) =>
  !phase || owner === null || !(phase.hiddenFor ?? []).includes(owner)

// The phases tickets of owner use, in order
export const phasesFor = (phases: PhaseOption[], owner: string | null) => phases.filter((p) => usesPhase(p, owner))

import { FormEvent, useState } from 'react'

import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import FormActions from 'components/molecules/FormActions'
import FormField from 'components/molecules/FormField'
import Modal from 'components/molecules/Modal'
import SelectField from 'components/molecules/SelectField'
import useAsyncAction from 'hooks/useAsyncAction'
import useOptions from 'hooks/useOptions'
import { phasesFor } from 'lib/phases'
import { TicketTypeInput, TypeWorkflow } from 'types/worklog'

import styles from 'styles/Maintenance.module.css'

type Props = {
  // The type to edit; none to add one
  editing?: TypeWorkflow
  // The types a new one's steps can be copied from
  types: TypeWorkflow[]
  onSave: (input: TicketTypeInput) => Promise<unknown>
  onClose: () => void
}

const STARTER = ''

// Adds a ticket type, or renames one: its name, the SPinno repos whose
// tickets can have it, and (adding) the steps it starts with. A built-in
// type keeps its repos.
export default function TicketTypeDialog(props: Props) {
  const { editing, types, onSave, onClose } = props
  const { options } = useOptions()
  const [label, setLabel] = useState(editing?.label ?? '')
  const [repos, setRepos] = useState<string[]>(editing?.repoValues ?? [])
  const [copyFrom, setCopyFrom] = useState(STARTER)
  const allPhases = options?.phases ?? []
  // The phases a type uses, in the table's order
  const usedBy = (type: string) => phasesFor(allPhases, type).map((p) => p.value)
  // A new type's phases: a copied type's, else every one
  const [phases, setPhases] = useState<string[] | null>(null)
  const picked = phases ?? (copyFrom ? usedBy(copyFrom) : allPhases.map((p) => p.value))
  const togglePhase = (value: string) =>
    setPhases(allPhases.map((p) => p.value).filter((v) => (v === value ? !picked.includes(v) : picked.includes(v))))
  // A copied type's steps need the phases they put time in
  const copiedNeeds = copyFrom
    ? [
        ...new Set(
          [...(options?.workflows[copyFrom]?.first ?? []), ...(options?.workflows[copyFrom]?.again ?? [])]
            .filter((s) => s.kind !== 'action')
            .map((s) => s.phase),
        ),
      ]
    : []
  const missing = copiedNeeds.filter((p) => !picked.includes(p))
  const { run, isBusy, error } = useAsyncAction()

  const allRepos = Object.values(options?.repos ?? {}).flat()
  const isBuiltIn = Boolean(editing?.builtIn)
  const name = label.trim()
  const isTaken = types.some((t) => t.type !== editing?.type && t.label.toLowerCase() === name.toLowerCase())
  const problem = !name
    ? 'Give it a name.'
    : isTaken
      ? 'Another ticket type has this name.'
      : repos.length === 0
        ? 'Pick at least one repo.'
        : !editing && picked.length === 0
          ? 'Pick at least one phase.'
          : !editing && missing.length > 0
            ? `The copied steps put time in ${missing
                .map((m) => allPhases.find((p) => p.value === m)?.label ?? m)
                .join(', ')}: switch ${missing.length > 1 ? 'them' : 'it'} on too.`
            : null

  const toggleRepo = (value: string) =>
    setRepos((now) =>
      now.includes(value) ? now.filter((r) => r !== value) : allRepos.map((r) => r.value).filter((r) => r === value || now.includes(r)),
    )

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (problem) return
    const input = editing ? { label: name, repos } : { label: name, repos, copyFrom, phases: picked }
    if (await run(() => onSave(input), { stayBusy: true })) {
      onClose()
    }
  }

  const startOptions = [
    { value: STARTER, label: 'A blank start: Work, then Review' },
    ...types.map((t) => ({ value: t.type, label: `A copy of ${t.label}’s steps (${t.workflow.first.length})` })),
  ]

  return (
    <Modal title={editing ? `Edit ${editing.label}` : 'New ticket type'} onClose={onClose}>
      <form className={styles.typeForm} onSubmit={handleSubmit}>
        <FormField
          label="Name"
          value={label}
          maxLength={40}
          required
          autoFocus
          placeholder="e.g. Bug fix"
          error={name && isTaken ? 'Taken' : undefined}
          onChange={(e) => setLabel(e.target.value)}
        />

        <fieldset className={styles.repoPicker} disabled={isBuiltIn}>
          <legend>Repos whose tickets can be this type</legend>
          {allRepos.map((r) => (
            <label key={r.value} className={styles.repoOption}>
              <input type="checkbox" checked={repos.includes(r.value)} onChange={() => toggleRepo(r.value)} />
              {r.label}
            </label>
          ))}
          {isBuiltIn && (
            <p className={styles.fieldNote}>
              A built-in type keeps its repos: a repo&apos;s first type is the one its tickets have when none was
              picked.
            </p>
          )}
        </fieldset>

        {!editing && (
          <SelectField
            label="Its steps start as"
            value={copyFrom}
            options={startOptions}
            onChange={(e) => {
              setCopyFrom(e.target.value)
              // Its phases follow the copied type's until picked by hand
              setPhases(null)
            }}
          />
        )}

        {!editing && (
          <fieldset className={styles.repoPicker}>
            <legend>Phases it uses ({picked.length})</legend>
            <div className={styles.phaseChips}>
              {allPhases.map((p) => {
                const isOn = picked.includes(p.value)
                return (
                  <button
                    key={p.value}
                    type="button"
                    role="switch"
                    aria-checked={isOn}
                    className={isOn ? `${styles.phaseChip} ${styles.phaseChipOn}` : styles.phaseChip}
                    onClick={() => togglePhase(p.value)}
                  >
                    <i style={{ background: p.color }} />
                    {p.shortLabel || p.label}
                    <Icon name={isOn ? 'check' : 'plus'} size={13} />
                  </button>
                )
              })}
            </div>
            <p className={styles.fieldNote}>
              Its rows show these columns. {copyFrom ? 'Its steps keep the copied phases.' : 'Its two starting steps, Work and Review, put their time in them.'}{' '}
              You can change both right after.
            </p>
          </fieldset>
        )}

        <FormActions onCancel={onClose} isBusy={isBusy} hint={error ?? problem} isError={Boolean(error)}>
          <Button type="submit" variant="primary" disabled={Boolean(problem) || isBusy}>
            {isBusy ? 'Saving…' : editing ? 'Save' : 'Add ticket type'}
          </Button>
        </FormActions>
      </form>
    </Modal>
  )
}

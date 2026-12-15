import { FormEvent, useEffect, useRef, useState } from 'react'

import Badge from 'components/atoms/Badge'
import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import Message from 'components/atoms/Message'
import TextInput from 'components/atoms/TextInput'
import ConfirmDialog from 'components/molecules/ConfirmDialog'
import Toast from 'components/molecules/Toast'
import useAsyncAction from 'hooks/useAsyncAction'
import useOptions from 'hooks/useOptions'
import usePhaseSettings from 'hooks/usePhaseSettings'
import useReorder, { moved } from 'hooks/useReorder'
import { DraftPhase, isSamePhases, MAX_PHASES, MAX_SHORT, newPhase, phaseProblems, toSaved } from 'lib/phaseDraft'
import { BLACKBOX } from 'lib/phases'

import styles from 'styles/Maintenance.module.css'

// Maintenance's phases: the timeline's time columns shared by every ticket
// type, in order, as one table to edit in place. Drag a row (or use its
// arrows) to move a column; the preview above shows the timeline's header as
// it will be. Added phases can be removed while no time is logged on them;
// the built-in six can't be. Which phases each type uses is set on its page,
// under Ticket types.
export default function PhaseSettings() {
  const { data, isLoading, error, notice, clearNotice, save, reset } = usePhaseSettings()
  const { options } = useOptions()
  const [draft, setDraft] = useState<DraftPhase[] | null>(null)
  const [newName, setNewName] = useState('')
  const [isResetting, setIsResetting] = useState(false)
  // The phase whose remove button was pressed, asking to confirm
  const [removing, setRemoving] = useState<DraftPhase | null>(null)
  const { run, isBusy, error: saveError } = useAsyncAction()
  // The short name field of a phase just added, to type in its details next
  const focusRow = useRef<string | null>(null)

  const saved = data?.phases ?? []
  const phases = draft ?? saved
  const isChanged = draft !== null && !isSamePhases(draft, saved)
  // BlackBox, then every ticket type (each once, though several repos offer it)
  const owners = [{ value: BLACKBOX, label: 'BlackBox' }]
  for (const t of Object.values(options?.ticketTypes ?? {}).flat()) {
    if (!owners.some((o) => o.value === t.value)) owners.push(t)
  }
  const usedByText = (p: DraftPhase) => {
    const users = owners.filter((o) => !p.hiddenFor.includes(o.value))
    if (users.length === owners.length) return 'Used by every type'
    if (users.length === 0) return 'Used by no type'
    return `Used by ${users.map((o) => o.label).join(', ')}`
  }
  const problems = phaseProblems(
    phases,
    owners.map((o) => o.value),
  )
  const hasProblem = problems.some(Boolean)
  const { dragProps, handleProps, dragging, over } = useReorder((from, to) => setDraft(moved(phases, from, to)))

  // Leaving with changes not saved asks first
  useEffect(() => {
    if (!isChanged) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [isChanged])

  useEffect(() => {
    if (!focusRow.current) return
    document.getElementById(`phase-${focusRow.current}-short`)?.focus()
    focusRow.current = null
  })

  const setPhase = (i: number, change: Partial<DraftPhase>) =>
    setDraft(phases.map((p, j) => (j === i ? { ...p, ...change } : p)))

  // What changed in a row since it was saved, to mark it
  const rowState = (p: DraftPhase, i: number) => {
    const before = saved.findIndex((s) => s.value === p.value)
    if (before < 0) return 'new'
    return JSON.stringify(saved[before]) !== JSON.stringify(p) || before !== i ? 'changed' : ''
  }

  // A new phase is used by every type; a type turns it off on its page
  const addPhase = (e: FormEvent) => {
    e.preventDefault()
    const added = { ...newPhase(phases), label: newName.trim() }
    focusRow.current = added.value
    setDraft([...phases, added])
    setNewName('')
  }

  const handleSave = async () => {
    if (await run(() => save(toSaved(phases)))) setDraft(null)
  }

  if (isLoading && !data) return <Message>Loading…</Message>

  return (
    <>
      {error && <Message variant="error">{error}</Message>}

      <div className={styles.preview}>
        <span className={styles.previewLabel}>Timeline columns</span>
        <div className={styles.previewRow} aria-label="Preview of the timeline's columns">
          {phases.map((p, i) => (
            <span key={p.value} className={problems[i] ? `${styles.chip} ${styles.chipInvalid}` : styles.chip}>
              <i style={{ background: p.color }} />
              {p.shortLabel.trim() || p.label.trim() || 'New'}
            </span>
          ))}
          <span className={`${styles.chip} ${styles.chipFixed}`}>Total</span>
        </div>
      </div>

      <p className={styles.ownerNote}>
        The columns every ticket type picks from. Which ones a type uses is set on its page under{' '}
        <strong>Ticket types</strong>.
      </p>

      <div className={styles.phaseTable} role="table" aria-label="Phases">
        <div className={`${styles.phaseRow} ${styles.phaseHead}`} role="row">
          <span role="columnheader" className={styles.colOrder}>
            Order
          </span>
          <span role="columnheader">Colour</span>
          <span role="columnheader">Name (spreadsheet header)</span>
          <span role="columnheader">Short name (timeline header)</span>
          <span role="columnheader">Description</span>
          <span role="columnheader" className={styles.srOnly}>
            Remove
          </span>
        </div>

        {phases.map((p, i) => {
          const state = rowState(p, i)
          const rowClass = [
            styles.phaseRow,
            state === 'new' && styles.rowNew,
            state === 'changed' && styles.rowChanged,
            problems[i] && styles.rowInvalid,
            dragging === i && styles.rowDragging,
            over === i && dragging !== i && styles.rowOver,
          ]
            .filter(Boolean)
            .join(' ')
          const name = p.label || 'new phase'
          return (
            <div key={p.value} className={rowClass} role="row" {...dragProps(i)}>
              <span className={styles.colOrder} role="cell">
                <span className={styles.grip} title="Drag to move" aria-hidden {...handleProps(i)}>
                  <Icon name="grip" size={16} />
                </span>
                <span className={styles.order}>{i + 1}</span>
                <span className={styles.arrows}>
                  <button
                    type="button"
                    onClick={() => setDraft(moved(phases, i, i - 1))}
                    disabled={i === 0}
                    aria-label={`Move ${name} left`}
                    title="Move left in the timeline"
                  >
                    <Icon name="arrowUp" size={14} />
                  </button>
                  <button
                    type="button"
                    onClick={() => setDraft(moved(phases, i, i + 1))}
                    disabled={i === phases.length - 1}
                    aria-label={`Move ${name} right`}
                    title="Move right in the timeline"
                  >
                    <Icon name="arrowDown" size={14} />
                  </button>
                </span>
              </span>
              <span role="cell" className={styles.colColor}>
                <input
                  type="color"
                  className={styles.colorInput}
                  value={p.color}
                  onChange={(e) => setPhase(i, { color: e.target.value })}
                  aria-label={`Colour of ${name}`}
                />
              </span>
              <span role="cell" className={styles.colName}>
                <TextInput
                  className={styles.cellInput}
                  value={p.label}
                  maxLength={60}
                  placeholder="Name"
                  aria-label="Name"
                  aria-invalid={Boolean(problems[i])}
                  onChange={(e) => setPhase(i, { label: e.target.value })}
                />
                {state && (
                  <span className={styles.rowBadges}>
                    {state === 'new' && <Badge tone="green">New</Badge>}
                    {state === 'changed' && <Badge tone="amber">Edited</Badge>}
                  </span>
                )}
                <span className={styles.usedBy}>{usedByText(p)}</span>
                {problems[i] && <span className={styles.cellError}>{problems[i]}</span>}
              </span>
              <span role="cell">
                <TextInput
                  id={`phase-${p.value}-short`}
                  className={styles.cellInput}
                  value={p.shortLabel}
                  maxLength={MAX_SHORT}
                  placeholder={p.label.slice(0, MAX_SHORT) || 'Short name'}
                  aria-label="Short name"
                  onChange={(e) => setPhase(i, { shortLabel: e.target.value })}
                />
              </span>
              <span role="cell" className={styles.colHint}>
                <TextInput
                  className={styles.cellInput}
                  value={p.hint}
                  maxLength={300}
                  placeholder="What this phase is"
                  aria-label="Description"
                  title={p.hint}
                  onChange={(e) => setPhase(i, { hint: e.target.value })}
                />
              </span>
              <span role="cell" className={styles.colRemove}>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => setRemoving(p)}
                  disabled={p.builtIn}
                  aria-label={`Remove ${name}`}
                  title={p.builtIn ? 'Built in: it can be renamed and moved, not removed' : 'Remove'}
                >
                  <Icon name="trash" size={16} />
                </Button>
              </span>
            </div>
          )
        })}

        <form className={styles.addRow} onSubmit={addPhase}>
          <Icon name="plus" size={16} />
          <TextInput
            className={styles.cellInput}
            value={newName}
            maxLength={60}
            placeholder={phases.length >= MAX_PHASES ? `At most ${MAX_PHASES} phases` : 'New phase name, e.g. Deploy'}
            aria-label="New phase name"
            disabled={phases.length >= MAX_PHASES}
            onChange={(e) => setNewName(e.target.value)}
          />
          <Button type="submit" variant="outline" disabled={!newName.trim() || phases.length >= MAX_PHASES}>
            Add phase
          </Button>
        </form>
      </div>

      <p className={styles.footnote}>
        Time already logged stays in its column when you rename or move it. A new phase is used by every ticket type
        until a type turns it off. Others see the changes when they reload.
      </p>

      <div className={isChanged ? `${styles.saveBar} ${styles.saveBarActive}` : styles.saveBar}>
        <span className={saveError ? `${styles.saveState} ${styles.saveError}` : styles.saveState}>
          {saveError
            ? saveError
            : isChanged
              ? hasProblem
                ? 'Fix the rows marked in red to save.'
                : 'You have changes that aren’t saved yet.'
              : data?.customized
                ? 'All saved. The phases differ from the built-in ones.'
                : 'All saved. These are the built-in phases.'}
        </span>
        {data?.customized && !isChanged && (
          <Button variant="ghost" onClick={() => setIsResetting(true)} disabled={isBusy}>
            <Icon name="restore" size={16} />
            Reset to built-in
          </Button>
        )}
        {isChanged && (
          <Button variant="outline" onClick={() => setDraft(null)} disabled={isBusy}>
            Discard
          </Button>
        )}
        <Button variant="primary" onClick={handleSave} disabled={!isChanged || hasProblem || isBusy}>
          {isBusy ? 'Saving…' : 'Save phases'}
        </Button>
      </div>

      {removing && (
        <ConfirmDialog
          title={`Remove ${removing.label.trim() ? `“${removing.label.trim()}”` : 'this phase'}?`}
          confirmLabel="Remove phase"
          busyLabel="Removing…"
          onConfirm={async () => {
            setDraft(phases.filter((p) => p.value !== removing.value))
          }}
          onClose={() => setRemoving(null)}
        >
          {rowState(removing, phases.indexOf(removing)) === 'new' ? (
            <>This phase hasn&apos;t been saved yet, so it&apos;s simply taken out.</>
          ) : (
            <>
              Its column disappears from every timeline, report and export when you save the phases. It can only be
              removed while no time is logged on it and no step puts its time there; until you save, Discard brings
              it back.
            </>
          )}
        </ConfirmDialog>
      )}

      {isResetting && (
        <ConfirmDialog
          title="Reset the phases?"
          confirmLabel="Reset to built-in"
          busyLabel="Resetting…"
          onConfirm={async () => {
            await reset()
            setDraft(null)
          }}
          onClose={() => setIsResetting(false)}
        >
          The six built-in phases come back with their original names, colours and order, and the phases you added
          are removed. This can&apos;t be done while time is logged on an added phase.
        </ConfirmDialog>
      )}

      <Toast message={notice} onDone={clearNotice} />
    </>
  )
}

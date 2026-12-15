import { useEffect, useState } from 'react'

import Badge from 'components/atoms/Badge'
import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import Message from 'components/atoms/Message'
import ConfirmDialog from 'components/molecules/ConfirmDialog'
import Toast from 'components/molecules/Toast'
import TicketTypeDialog from 'components/organisms/TicketTypeDialog'
import WorkflowEditor from 'components/organisms/WorkflowEditor'
import useAsyncAction from 'hooks/useAsyncAction'
import useOptions from 'hooks/useOptions'
import useWorkflows from 'hooks/useWorkflows'
import { BLACKBOX, phasesFor } from 'lib/phases'
import { hasProblems, isSameDraft, problemsOf, toDraft } from 'lib/workflowDraft'
import { PhaseOption, TypeWorkflow, WorkflowInput } from 'types/worklog'

import styles from 'styles/Maintenance.module.css'

// Maintenance's ticket types: every type (and BlackBox) as a card, and the
// one picked set up in one place: the phases it uses, then its steps, whose
// time goes in those phases. One Save keeps both. Changes to each type are
// kept while moving between them, until saved or discarded.
export default function WorkflowSettings() {
  const { data, isLoading, error, notice, clearNotice, save, saveBlackBox, reset, createType, updateType, deleteType } =
    useWorkflows()
  const { options } = useOptions()
  const [selected, setSelected] = useState<string | null>(null)
  const [drafts, setDrafts] = useState<Record<string, WorkflowInput>>({})
  // BlackBox's phases being changed; null while unchanged
  const [blackBoxDraft, setBlackBoxDraft] = useState<string[] | null>(null)
  const [isResetting, setIsResetting] = useState(false)
  // The type dialog: adding one, or editing the one shown
  const [typeDialog, setTypeDialog] = useState<'add' | 'edit' | null>(null)
  const [isDeleting, setIsDeleting] = useState(false)
  const { run, isBusy, error: saveError } = useAsyncAction()

  const allPhases = options?.phases ?? []
  const phaseName = (value: string) => allPhases.find((p) => p.value === value)?.label ?? value
  // The phases a type (or BlackBox) uses as saved, in the table's order
  const usedOf = (key: string) => phasesFor(allPhases, key).map((p) => p.value)

  const types = data?.types ?? []
  const isBlackBox = selected === BLACKBOX
  const current = isBlackBox ? undefined : (types.find((t) => t.type === selected) ?? types[0])
  const savedDraft = (t: TypeWorkflow) => toDraft(t.workflow, usedOf(t.type))
  const draftOf = (t: TypeWorkflow) => drafts[t.type] ?? savedDraft(t)
  const isChanged = (t: TypeWorkflow) => Boolean(drafts[t.type]) && !isSameDraft(drafts[t.type], savedDraft(t))
  const blackBoxUsed = blackBoxDraft ?? usedOf(BLACKBOX)
  const isBlackBoxChanged = blackBoxDraft !== null && blackBoxDraft.join() !== usedOf(BLACKBOX).join()
  const anyChanged = types.some(isChanged) || isBlackBoxChanged

  // Leaving with changes not saved asks first
  useEffect(() => {
    if (!anyChanged) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [anyChanged])

  const forget = (t: TypeWorkflow) =>
    setDrafts((all) => {
      const rest = { ...all }
      delete rest[t.type]
      return rest
    })

  const draft = current ? draftOf(current) : null
  const problems = draft ? problemsOf(draft, phaseName) : null
  const canSave = Boolean(current && isChanged(current) && problems && !hasProblems(problems)) && !isBusy
  const setDraft = (d: WorkflowInput) => current && setDrafts((all) => ({ ...all, [current.type]: d }))

  // Turns a phase on or off, keeping the list in the table's order
  const toggled = (used: string[], phase: string) =>
    allPhases.map((p) => p.value).filter((v) => (v === phase ? !used.includes(v) : used.includes(v)))

  // The phases a step's time can go in: the type's, and one a step still
  // points at though it's off, so the step shows it (marked) until changed
  const stepPhases = (d: WorkflowInput): PhaseOption[] => {
    const pointedAt = new Set([...d.first, ...d.again].filter((s) => s.kind !== 'action').map((s) => s.phase))
    return allPhases
      .filter((p) => d.phases?.includes(p.value) || pointedAt.has(p.value))
      .map((p) => (d.phases?.includes(p.value) ? p : { ...p, label: `${p.label} (off for this type)` }))
  }

  const handleSave = async () => {
    if (isBlackBox) {
      if (blackBoxDraft && (await run(() => saveBlackBox(blackBoxDraft)))) setBlackBoxDraft(null)
      return
    }
    if (!current || !draft) return
    if (await run(() => save(current, draft))) forget(current)
  }

  const typeCard = (key: string, label: string, meta: string, changed: boolean, badge?: string) => {
    const isActive = isBlackBox ? key === BLACKBOX : key === current?.type
    return (
      <button
        key={key}
        type="button"
        role="tab"
        aria-selected={isActive}
        className={isActive ? `${styles.tab} ${styles.tabActive}` : styles.tab}
        onClick={() => setSelected(key)}
      >
        <span className={styles.tabLabel}>
          {label}
          {changed && <span className={styles.unsavedDot} title="Changes not saved" />}
        </span>
        <span className={styles.tabMeta}>
          {meta}
          {badge && <Badge tone="accent">{badge}</Badge>}
        </span>
      </button>
    )
  }

  // The phases a type uses, as chips to switch on and off
  const phaseChips = (used: string[], onToggle: (phase: string) => void, lockedWhy?: (p: PhaseOption) => string) => (
    <div className={styles.phaseChips}>
      {allPhases.map((p) => {
        const isOn = used.includes(p.value)
        const locked = lockedWhy?.(p)
        return (
          <button
            key={p.value}
            type="button"
            role="switch"
            aria-checked={isOn}
            className={isOn ? `${styles.phaseChip} ${styles.phaseChipOn}` : styles.phaseChip}
            onClick={() => onToggle(p.value)}
            disabled={Boolean(locked)}
            title={locked ?? (isOn ? `Switch ${p.label} off` : `Switch ${p.label} on`)}
          >
            <i style={{ background: p.color }} />
            {p.shortLabel || p.label}
            <Icon name={isOn ? 'check' : 'plus'} size={13} />
          </button>
        )
      })}
    </div>
  )

  return (
    <>
      {error && <Message variant="error">{error}</Message>}

      {isLoading && !data ? (
        <Message>Loading…</Message>
      ) : (
        <>
          <div className={styles.tabs} role="tablist" aria-label="Ticket types">
            {types.map((t) =>
              typeCard(
                t.type,
                t.label,
                `${t.repos.join(', ')} · ${usedOf(t.type).length} phases · ${t.workflow.first.length} steps`,
                isChanged(t),
                t.builtIn && t.customized ? 'Changed' : undefined,
              ),
            )}
            {typeCard(BLACKBOX, 'BlackBox', `Its steps are its phases · ${usedOf(BLACKBOX).length} phases`, isBlackBoxChanged)}
            <button type="button" className={`${styles.tab} ${styles.tabNew}`} onClick={() => setTypeDialog('add')}>
              <span className={styles.tabLabel}>
                <Icon name="plus" size={16} />
                New ticket type
              </span>
              <span className={styles.tabMeta}>Pick its repos and phases, then its steps</span>
            </button>
          </div>

          {isBlackBox && (
            <>
              <div className={styles.typeBar}>
                <div>
                  <h2>BlackBox</h2>
                  <p>BlackBox tickets have no type: they go through the phases they use as their steps, in order.</p>
                </div>
              </div>
              <section className={styles.typeSection} aria-labelledby="blackbox-phases">
                <h3 id="blackbox-phases">
                  Phases BlackBox uses <span className={styles.count}>{blackBoxUsed.length}</span>
                </h3>
                <p className={styles.hint}>The built-in six always stay on: its confirmations and reviews need them.</p>
                {phaseChips(
                  blackBoxUsed,
                  (phase) => setBlackBoxDraft(toggled(blackBoxUsed, phase)),
                  (p) => (p.builtIn ? 'Built in: BlackBox tickets always use it' : ''),
                )}
              </section>
            </>
          )}

          {current && draft && problems && (
            <>
              <div className={styles.typeBar}>
                <div>
                  <h2>{current.label}</h2>
                  <p>Used by {current.repos.join(', ')}</p>
                </div>
                <div className={styles.stepTools}>
                  <Button variant="outline" size="sm" onClick={() => setTypeDialog('edit')}>
                    <Icon name="edit" size={14} />
                    {current.builtIn ? 'Rename' : 'Edit type'}
                  </Button>
                  {!current.builtIn && (
                    <Button variant="ghost" size="sm" onClick={() => setIsDeleting(true)}>
                      <Icon name="trash" size={14} />
                      Delete type
                    </Button>
                  )}
                </div>
              </div>

              <section className={styles.typeSection} aria-labelledby="type-phases">
                <h3 id="type-phases">
                  <span className={styles.stepBadge}>1</span>
                  Phases {current.label} uses{' '}
                  <span className={styles.count}>
                    {draft.phases?.length ?? 0} of {allPhases.length}
                  </span>
                </h3>
                <p className={styles.hint}>
                  Its rows show these columns; the others are greyed out. Its steps below put their time in one of them.
                </p>
                {phaseChips(draft.phases ?? [], (phase) =>
                  setDraft({ ...draft, phases: toggled(draft.phases ?? [], phase) }),
                )}
              </section>

              <section className={styles.typeSection} aria-labelledby="type-steps">
                <h3 id="type-steps">
                  <span className={styles.stepBadge}>2</span>
                  Steps
                </h3>
                <div role="tabpanel" aria-label={`${current.label} steps`}>
                  <WorkflowEditor
                    // Each type starts on its first step
                    key={current.type}
                    draft={draft}
                    problems={problems}
                    phases={stepPhases(draft)}
                    onChange={setDraft}
                  />
                </div>
              </section>

              <p className={styles.footnote}>
                Saved changes apply to every {current.label} ticket, including ones in progress. A ticket on a step you
                remove carries on from the step its logged time says it’s at. Others see the changes when they reload.
              </p>
            </>
          )}

          {(isBlackBox || current) && (
            <div
              className={
                (isBlackBox ? isBlackBoxChanged : current && isChanged(current))
                  ? `${styles.saveBar} ${styles.saveBarActive}`
                  : styles.saveBar
              }
            >
              <span className={saveError ? `${styles.saveState} ${styles.saveError}` : styles.saveState}>
                {saveError
                  ? saveError
                  : isBlackBox
                    ? isBlackBoxChanged
                      ? 'You have changes to BlackBox that aren’t saved yet.'
                      : 'All saved.'
                    : current && isChanged(current)
                      ? problems && hasProblems(problems)
                        ? 'Fix what’s marked in red to save.'
                        : `You have changes to ${current.label} that aren’t saved yet.`
                      : current && !current.builtIn
                        ? 'All saved.'
                        : current?.customized
                          ? 'All saved. These steps differ from the built-in ones.'
                          : 'All saved. These are the built-in steps.'}
              </span>
              {current?.builtIn && current.customized && !isChanged(current) && (
                <Button variant="ghost" onClick={() => setIsResetting(true)} disabled={isBusy}>
                  <Icon name="restore" size={16} />
                  Reset steps to built-in
                </Button>
              )}
              {(isBlackBox ? isBlackBoxChanged : current && isChanged(current)) && (
                <Button
                  variant="outline"
                  onClick={() => (isBlackBox ? setBlackBoxDraft(null) : current && forget(current))}
                  disabled={isBusy}
                >
                  Discard
                </Button>
              )}
              <Button
                variant="primary"
                onClick={handleSave}
                disabled={isBlackBox ? !isBlackBoxChanged || isBusy : !canSave}
              >
                {isBusy ? 'Saving…' : `Save ${isBlackBox ? 'BlackBox' : current?.label}`}
              </Button>
            </div>
          )}
        </>
      )}

      {isResetting && current && (
        <ConfirmDialog
          title={`Reset ${current.label}’s steps?`}
          confirmLabel="Reset to built-in"
          busyLabel="Resetting…"
          onConfirm={async () => {
            await reset(current)
            forget(current)
          }}
          onClose={() => setIsResetting(false)}
        >
          {current.label} tickets go back to the steps the app came with. The changes you saved to them are lost.
        </ConfirmDialog>
      )}

      {typeDialog && (
        <TicketTypeDialog
          editing={typeDialog === 'edit' ? current : undefined}
          types={types}
          onSave={async (input) => {
            if (typeDialog === 'edit' && current) return updateType(current, input)
            const created = await createType(input)
            if (created) setSelected(created.type)
          }}
          onClose={() => setTypeDialog(null)}
        />
      )}

      {isDeleting && current && (
        <ConfirmDialog
          title={`Delete ${current.label}?`}
          confirmLabel="Delete ticket type"
          onConfirm={async () => {
            await deleteType(current)
            forget(current)
            setSelected(null)
          }}
          onClose={() => setIsDeleting(false)}
        >
          {current.label} and its steps are deleted, and the forms stop offering it. This can only be done while no
          ticket is {current.label}.
        </ConfirmDialog>
      )}

      <Toast message={notice} onDone={clearNotice} />
    </>
  )
}

import { useState } from 'react'

import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import ConfirmDialog from 'components/molecules/ConfirmDialog'
import FlowStepForm, { KINDS } from 'components/organisms/FlowStepForm'
import useReorder, { moved } from 'hooks/useReorder'
import { PHASE_COLORS } from 'lib/colors'
import { shortPhase } from 'lib/phases'
import { newStep, Problems, removeStep, Round } from 'lib/workflowDraft'
import { FlowStep, Option, WorkflowInput } from 'types/worklog'

import styles from 'styles/Maintenance.module.css'

type Props = {
  draft: WorkflowInput
  problems: Problems
  phases: Option[]
  onChange: (draft: WorkflowInput) => void
}

const ROUNDS: { round: Round; title: string; hint: string }[] = [
  { round: 'first', title: 'Original work', hint: 'A new ticket goes through these in order.' },
  { round: 'again', title: 'Review-back', hint: 'After a review asks for changes and starts a review-back.' },
]

type Selected = { round: Round; index: number }

// The field to put the cursor in when a step's form opens: its name for a
// step just added, its description for a box clicked
type Focus = 'name' | 'description' | undefined

// A ticket type's steps, to change: the original work's and a review-back's
// as boxes joined by arrows, the step picked among them in a form below. (A review set to
// redo the steps redoes the original work, its first step renamed “Revise
// issue”, so it has no list of its own.)
export default function WorkflowEditor(props: Props) {
  const { draft, problems, phases, onChange } = props
  const [selected, setSelected] = useState<Selected>({ round: 'first', index: 0 })
  const [focus, setFocus] = useState<Focus>(undefined)
  // The step whose Remove was pressed, asking to confirm
  const [removing, setRemoving] = useState<Selected | null>(null)
  const firstPhase = phases[0]?.value ?? 'investigation'

  const setRound = (round: Round, steps: FlowStep[]) => onChange({ ...draft, [round]: steps })
  const move = (round: Round, from: number, to: number) => {
    setRound(round, moved(draft[round], from, to))
    if (selected.round === round && selected.index === from) setSelected({ round, index: to })
  }
  const add = (round: Round) => {
    setRound(round, [...draft[round], newStep(draft[round], firstPhase)])
    setSelected({ round, index: draft[round].length })
    // The page stays put: the box picked says its form is below
    setFocus(undefined)
  }
  const remove = (round: Round, index: number) => {
    setRound(round, removeStep(draft[round], index))
    setSelected({ round, index: Math.max(0, index - 1) })
    setFocus(undefined)
  }

  // The step picked, if it's still there (e.g. not discarded)
  const current = draft[selected.round][selected.index] ? selected : draft.first[0] ? { round: 'first' as Round, index: 0 } : null
  const currentSteps = current ? draft[current.round] : []

  return (
    <div className={styles.stepsLayout}>
      <div className={styles.flowList}>
        {ROUNDS.map(({ round, title, hint }) => (
          <StepFlow
            key={round}
            title={title}
            hint={hint}
            steps={draft[round]}
            problems={problems[round]}
            selectedIndex={current?.round === round ? current.index : null}
            onSelect={(index) => {
              setSelected({ round, index })
              setFocus(undefined)
            }}
            onMove={(from, to) => move(round, from, to)}
            onAdd={() => add(round)}
            onCopy={round === 'again' && draft.first.length > 0 ? () => setRound('again', draft.first) : undefined}
          />
        ))}
        {problems.general && (
          <p className={styles.problem} role="alert">
            <Icon name="alert" size={14} />
            {problems.general}
          </p>
        )}
      </div>

      <div className={styles.stepDetail}>
        {current ? (
          <FlowStepForm
            // A fresh form for each step, so its first field can take focus
            key={`${current.round}-${current.index}`}
            step={currentSteps[current.index]}
            number={current.index + 1}
            focus={focus}
            roundTitle={ROUNDS.find((r) => r.round === current.round)?.title ?? ''}
            earlier={currentSteps.slice(0, current.index)}
            phases={phases}
            problem={problems[current.round][current.index]}
            canMoveUp={current.index > 0}
            canMoveDown={current.index < currentSteps.length - 1}
            onChange={(s) => setRound(current.round, currentSteps.map((old, j) => (j === current.index ? s : old)))}
            onMove={(by) => move(current.round, current.index, current.index + by)}
            onRemove={() => setRemoving(current)}
          />
        ) : (
          <p className={styles.empty}>Add a step to start.</p>
        )}
      </div>

      {removing && draft[removing.round][removing.index] && (
        <ConfirmDialog
          title={`Remove “${draft[removing.round][removing.index].label.trim() || 'Untitled step'}”?`}
          confirmLabel="Remove step"
          busyLabel="Removing…"
          onConfirm={async () => remove(removing.round, removing.index)}
          onClose={() => setRemoving(null)}
        >
          It&apos;s taken out of the {ROUNDS.find((r) => r.round === removing.round)?.title.toLowerCase()} steps. Nothing
          changes for anyone until you save; until then, Discard brings it back.
        </ConfirmDialog>
      )}
    </div>
  )
}

type StepFlowProps = {
  title: string
  hint: string
  steps: FlowStep[]
  problems: (string | undefined)[]
  selectedIndex: number | null
  onSelect: (index: number) => void
  onMove: (from: number, to: number) => void
  onAdd: () => void
  onCopy?: () => void
}

// One round's steps as boxes joined by arrows, in the order a ticket goes
// through them. Click a box to edit it below; drag one by its grip to move it.
function StepFlow(props: StepFlowProps) {
  const { title, hint, steps, problems, selectedIndex, onSelect, onMove, onAdd, onCopy } = props
  const { dragProps, handleProps, dragging, over } = useReorder(onMove)

  return (
    <section className={styles.flowGroup} aria-label={title}>
      <div className={styles.listTitle}>
        <h3>
          {title} <span className={styles.count}>{steps.length}</span>
        </h3>
        <p>{hint}</p>
      </div>

      {steps.length === 0 && (
        <div className={styles.listEmpty}>
          <p>No steps: a review can’t start a review-back.</p>
          {onCopy && (
            <Button variant="outline" size="sm" onClick={onCopy}>
              Copy the original steps
            </Button>
          )}
        </div>
      )}

      <ol className={styles.flow}>
        {steps.map((s, i) => {
          const kind = KINDS.find((k) => k.value === s.kind)?.label ?? s.kind
          const boxClass = [
            styles.flowBox,
            selectedIndex === i && styles.flowBoxActive,
            problems[i] && styles.flowBoxInvalid,
            dragging === i && styles.rowDragging,
            over === i && dragging !== i && styles.flowBoxOver,
          ]
            .filter(Boolean)
            .join(' ')
          return (
            <li key={`${s.key}-${i}`} className={styles.flowItem}>
              <div className={boxClass} {...dragProps(i)}>
                <span className={styles.flowGrip} title="Drag to move" aria-hidden {...handleProps(i)}>
                  <Icon name="grip" size={14} />
                </span>
                <button
                  type="button"
                  className={styles.flowButton}
                  onClick={() => onSelect(i)}
                  aria-current={selectedIndex === i ? 'step' : undefined}
                >
                  <span className={styles.flowHead}>
                    <span className={styles.listNumber}>{i + 1}</span>
                    <span className={styles.listName}>
                      {s.label || 'Untitled step'}
                      {problems[i] && <Icon name="alert" size={14} />}
                    </span>
                  </span>
                  <span className={styles.listMeta}>
                    {kind} · {s.who || 'You'}
                    {s.kind !== 'action' && (
                      <>
                        {' · '}
                        <i style={{ background: PHASE_COLORS[s.phase] }} />
                        {shortPhase(s.phase, s.phase)}
                      </>
                    )}
                  </span>
                  <span className={s.hint ? styles.flowHint : `${styles.flowHint} ${styles.flowHintEmpty}`}>
                    {s.hint || 'Click to add a description'}
                  </span>
                  {selectedIndex === i && (
                    <span className={styles.flowEditing}>
                      <Icon name="arrowDown" size={12} />
                      Editing below
                    </span>
                  )}
                </button>
              </div>
              <span className={styles.flowArrow}>
                <Icon name="arrowRight" size={18} />
              </span>
            </li>
          )
        })}
        <li className={styles.flowItem}>
          <button type="button" className={styles.flowAdd} onClick={onAdd}>
            <Icon name="plus" size={16} />
            Add step
          </button>
        </li>
      </ol>
    </section>
  )
}

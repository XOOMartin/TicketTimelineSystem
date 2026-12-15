import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import FormField from 'components/molecules/FormField'
import SelectField from 'components/molecules/SelectField'
import TextAreaField from 'components/molecules/TextAreaField'
import { FlowStep, Option } from 'types/worklog'

import styles from 'styles/Maintenance.module.css'

export const KINDS: { value: FlowStep['kind']; label: string; hint: string }[] = [
  { value: 'work', label: 'Work', hint: 'Timed with the timer' },
  { value: 'review', label: 'Review', hint: 'Someone else’s: time typed in, then a result' },
  { value: 'action', label: 'Action', hint: 'One click, no time' },
]

// What "Changes requested" on a review does, as one choice
const NONE = 'none'
const NEW_ROUND = 'new_round'
const RESTART = 'restart'
const BACK = 'back:'

const changesValue = (s: FlowStep) =>
  s.changesTo ? BACK + s.changesTo : s.changesNewRound ? NEW_ROUND : s.changesRestart ? RESTART : NONE

const withChanges = (s: FlowStep, value: string): FlowStep => ({
  ...s,
  changesTo: value.startsWith(BACK) ? value.slice(BACK.length) : '',
  changesNewRound: value === NEW_ROUND,
  changesRestart: value === RESTART,
})

type Props = {
  step: FlowStep
  number: number
  // The field to put the cursor in when it opens, if any
  focus?: 'name' | 'description'
  roundTitle: string
  // The steps before it in its round, which a review can send the ticket back to
  earlier: FlowStep[]
  phases: Option[]
  // What's wrong with it, if anything
  problem?: string
  canMoveUp: boolean
  canMoveDown: boolean
  onChange: (step: FlowStep) => void
  onMove: (by: -1 | 1) => void
  onRemove: () => void
}

// The step picked in Maintenance's list, to change: its name, who does it,
// how it's filled in, the column its time goes in, and for a review, what
// its results do.
export default function FlowStepForm(props: Props) {
  const { step, number, focus, roundTitle, earlier, phases, problem, canMoveUp, canMoveDown, onChange, onMove, onRemove } =
    props
  const set = (change: Partial<FlowStep>) => onChange({ ...step, ...change })
  const isReview = step.kind === 'review'

  const changeOptions: Option[] = [
    { value: NONE, label: 'Nothing: it can only be approved' },
    ...earlier.map((s) => ({ value: BACK + s.key, label: `Go back to “${s.label || 'Untitled step'}”` })),
    { value: NEW_ROUND, label: 'Start a review-back (the review-back steps)' },
    { value: RESTART, label: 'Start a review-back that redoes the original steps' },
  ]

  return (
    <div className={styles.detail}>
      <div className={styles.detailHead}>
        <div>
          <span className={styles.detailEyebrow}>
            {roundTitle} · step {number}
          </span>
          <h3>{step.label || 'Untitled step'}</h3>
        </div>
        <div className={styles.stepTools}>
          <Button variant="ghost" size="sm" onClick={() => onMove(-1)} disabled={!canMoveUp}>
            <Icon name="arrowUp" size={14} />
            Up
          </Button>
          <Button variant="ghost" size="sm" onClick={() => onMove(1)} disabled={!canMoveDown}>
            <Icon name="arrowDown" size={14} />
            Down
          </Button>
          <Button variant="ghost" size="sm" onClick={onRemove}>
            <Icon name="trash" size={14} />
            Remove
          </Button>
        </div>
      </div>

      {problem && (
        <p className={styles.problem} role="alert">
          <Icon name="alert" size={14} />
          {problem}
        </p>
      )}

      <div className={styles.detailFields}>
        <FormField
          label="Name"
          value={step.label}
          maxLength={60}
          required
          autoFocus={focus === 'name' || (focus === 'description' && !step.label)}
          onChange={(e) => set({ label: e.target.value })}
        />
        <FormField
          label="Who does it"
          value={step.who}
          maxLength={80}
          placeholder="You"
          onChange={(e) => set({ who: e.target.value })}
        />
        <div className={styles.wide}>
          <TextAreaField
            label="Description"
            value={step.hint}
            maxLength={300}
            rows={3}
            autoFocus={focus === 'description' && Boolean(step.label)}
            // The cursor at the end of the text, to carry on typing
            onFocus={(e) => e.currentTarget.setSelectionRange(e.currentTarget.value.length, e.currentTarget.value.length)}
            placeholder="What to do in this step, shown under its name in the progress form"
            onChange={(e) => set({ hint: e.target.value })}
          />
        </div>
        <div className={styles.wide}>
          <span className={styles.fieldTitle}>Kind</span>
          <div className={styles.kindPicker} role="radiogroup" aria-label="Kind">
            {KINDS.map((k) => (
              <button
                key={k.value}
                type="button"
                role="radio"
                aria-checked={step.kind === k.value}
                className={step.kind === k.value ? `${styles.kind} ${styles.kindActive}` : styles.kind}
                onClick={() => set({ kind: k.value })}
              >
                <strong>{k.label}</strong>
                <span>{k.hint}</span>
              </button>
            ))}
          </div>
        </div>
        {step.kind === 'action' ? (
          <div className={styles.noTime}>
            <span>Time goes in</span>
            <p>No column: an action takes no time</p>
          </div>
        ) : (
          <div>
            <SelectField
              label="Time goes in"
              value={step.phase}
              options={phases}
              onChange={(e) => set({ phase: e.target.value })}
            />
            <p className={styles.fieldNote}>Only the phases this type uses (1 above).</p>
          </div>
        )}
        {isReview && (
          <>
            <FormField
              label="Approve button"
              value={step.approveLabel}
              maxLength={30}
              placeholder="Approved"
              onChange={(e) => set({ approveLabel: e.target.value })}
            />
            <div className={styles.wide}>
              <SelectField
                label="“Changes requested” does"
                value={changesValue(step)}
                options={changeOptions}
                onChange={(e) => onChange(withChanges(step, e.target.value))}
              />
            </div>
          </>
        )}
      </div>
    </div>
  )
}

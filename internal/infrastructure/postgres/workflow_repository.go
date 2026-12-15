package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"crud_app/internal/domain/worklog"
)

// WorkflowRepository is a PostgreSQL worklog.WorkflowRepository.
type WorkflowRepository struct {
	db *sql.DB
}

func NewWorkflowRepository(db *sql.DB) *WorkflowRepository {
	return &WorkflowRepository{db: db}
}

// storedWorkflow is a workflow as kept in ticket_workflows.steps. Its own
// type, so renaming a Go field can't change what's stored.
type storedWorkflow struct {
	First []storedStep `json:"first"`
	Again []storedStep `json:"again"`
}

type storedStep struct {
	Key             string `json:"key"`
	Label           string `json:"label"`
	Who             string `json:"who"`
	Kind            string `json:"kind"`
	Phase           string `json:"phase"`
	Hint            string `json:"hint"`
	ChangesTo       string `json:"changesTo,omitempty"`
	ChangesNewRound bool   `json:"changesNewRound,omitempty"`
	ChangesRestart  bool   `json:"changesRestart,omitempty"`
	ApproveLabel    string `json:"approveLabel,omitempty"`
}

func toStoredSteps(steps []worklog.FlowStep) []storedStep {
	stored := make([]storedStep, len(steps))
	for i, s := range steps {
		stored[i] = storedStep{
			Key: s.Key, Label: s.Label, Who: s.Who, Kind: string(s.Kind), Phase: string(s.Phase), Hint: s.Hint,
			ChangesTo: s.ChangesTo, ChangesNewRound: s.ChangesNewRound, ChangesRestart: s.ChangesRestart,
			ApproveLabel: s.ApproveLabel,
		}
	}
	return stored
}

func fromStoredSteps(stored []storedStep) []worklog.FlowStep {
	if len(stored) == 0 {
		return nil
	}
	steps := make([]worklog.FlowStep, len(stored))
	for i, s := range stored {
		steps[i] = worklog.FlowStep{
			Key: s.Key, Label: s.Label, Who: s.Who, Kind: worklog.StepKind(s.Kind), Phase: worklog.Phase(s.Phase),
			Hint: s.Hint, ChangesTo: s.ChangesTo, ChangesNewRound: s.ChangesNewRound, ChangesRestart: s.ChangesRestart,
			ApproveLabel: s.ApproveLabel,
		}
	}
	return steps
}

func (r *WorkflowRepository) FindAll(ctx context.Context) (map[worklog.TicketType]worklog.Workflow, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT ticket_type, steps FROM ticket_workflows`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[worklog.TicketType]worklog.Workflow{}
	for rows.Next() {
		var t, raw string
		if err := rows.Scan(&t, &raw); err != nil {
			return nil, err
		}
		var stored storedWorkflow
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			return nil, fmt.Errorf("workflow of %s: %w", t, err)
		}
		all[worklog.TicketType(t)] = worklog.Workflow{First: fromStoredSteps(stored.First), Again: fromStoredSteps(stored.Again)}
	}
	return all, rows.Err()
}

func (r *WorkflowRepository) Save(ctx context.Context, t worklog.TicketType, w worklog.Workflow, at time.Time) error {
	raw, err := json.Marshal(storedWorkflow{First: toStoredSteps(w.First), Again: toStoredSteps(w.Again)})
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO ticket_workflows (ticket_type, steps, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (ticket_type) DO UPDATE SET steps = EXCLUDED.steps, updated_at = EXCLUDED.updated_at`,
		string(t), string(raw), formatTime(at))
	return err
}

func (r *WorkflowRepository) Delete(ctx context.Context, t worklog.TicketType) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM ticket_workflows WHERE ticket_type = $1`, string(t))
	return err
}

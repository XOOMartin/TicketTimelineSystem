package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"crud_app/internal/domain/worklog"
)

// PhaseRepository is a PostgreSQL worklog.PhaseRepository.
type PhaseRepository struct {
	db *sql.DB
}

func NewPhaseRepository(db *sql.DB) *PhaseRepository {
	return &PhaseRepository{db: db}
}

func (r *PhaseRepository) FindAll(ctx context.Context) ([]worklog.PhaseSetting, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT phase, label, short_label, hint, color, hidden_for FROM ticket_phases ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []worklog.PhaseSetting
	for rows.Next() {
		var s worklog.PhaseSetting
		var phase, hidden string
		if err := rows.Scan(&phase, &s.Label, &s.ShortLabel, &s.Hint, &s.Color, &hidden); err != nil {
			return nil, err
		}
		s.Phase = worklog.Phase(phase)
		if hidden != "" {
			s.HiddenFor = strings.Split(hidden, ",")
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

func (r *PhaseRepository) SaveAll(ctx context.Context, phases []worklog.PhaseSetting, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op once committed
	if _, err := tx.ExecContext(ctx, `DELETE FROM ticket_phases`); err != nil {
		return err
	}
	for i, s := range phases {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ticket_phases (phase, position, label, short_label, hint, color, hidden_for, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			string(s.Phase), i, s.Label, s.ShortLabel, s.Hint, s.Color, strings.Join(s.HiddenFor, ","),
			formatTime(at)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IsUsed looks for time logged on the phase, a timer on it, or a ticket
// whose step is it.
func (r *PhaseRepository) IsUsed(ctx context.Context, p worklog.Phase) (bool, error) {
	var used bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM checkins WHERE phase = $1)
			OR EXISTS (SELECT 1 FROM timers WHERE phase = $1)
			OR EXISTS (SELECT 1 FROM ticket_progress WHERE step = $1 AND NOT finished)`,
		string(p)).Scan(&used)
	return used, err
}

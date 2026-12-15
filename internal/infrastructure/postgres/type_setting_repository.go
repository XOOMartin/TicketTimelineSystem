package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"crud_app/internal/domain/project"
	"crud_app/internal/domain/worklog"
)

// TypeSettingRepository is a PostgreSQL worklog.TypeSettingRepository.
type TypeSettingRepository struct {
	db *sql.DB
}

func NewTypeSettingRepository(db *sql.DB) *TypeSettingRepository {
	return &TypeSettingRepository{db: db}
}

func (r *TypeSettingRepository) FindAll(ctx context.Context) ([]worklog.TypeSetting, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT type, label, repos FROM ticket_type_settings ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []worklog.TypeSetting
	for rows.Next() {
		var t, label, repos string
		if err := rows.Scan(&t, &label, &repos); err != nil {
			return nil, err
		}
		s := worklog.TypeSetting{Type: worklog.TicketType(t), Label: label, BuiltIn: worklog.IsBuiltInType(worklog.TicketType(t))}
		for _, repo := range strings.Split(repos, ",") {
			if repo != "" {
				s.Repos = append(s.Repos, project.Repo(repo))
			}
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

func (r *TypeSettingRepository) SaveAll(ctx context.Context, types []worklog.TypeSetting, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op once committed
	if _, err := tx.ExecContext(ctx, `DELETE FROM ticket_type_settings`); err != nil {
		return err
	}
	for i, s := range types {
		repos := make([]string, len(s.Repos))
		for j, repo := range s.Repos {
			repos[j] = string(repo)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ticket_type_settings (type, position, label, repos, updated_at) VALUES ($1, $2, $3, $4, $5)`,
			string(s.Type), i, s.Label, strings.Join(repos, ","), formatTime(at)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *TypeSettingRepository) IsUsed(ctx context.Context, t worklog.TicketType, repo project.Repo) (bool, error) {
	var used bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM ticket_types WHERE type = $1 AND ($2 = '' OR repo = $2))`,
		string(t), string(repo)).Scan(&used)
	return used, err
}

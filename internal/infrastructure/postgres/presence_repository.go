package postgres

import (
	"context"
	"database/sql"
	"time"

	"crud_app/internal/domain/user"
)

// PresenceRepository is a PostgreSQL user.PresenceRepository.
type PresenceRepository struct {
	db *sql.DB
}

func NewPresenceRepository(db *sql.DB) *PresenceRepository {
	return &PresenceRepository{db: db}
}

func (r *PresenceRepository) Seen(ctx context.Context, id user.ID, at time.Time) error {
	return r.save(ctx, id, at, false)
}

func (r *PresenceRepository) Left(ctx context.Context, id user.ID, at time.Time) error {
	return r.save(ctx, id, at, true)
}

func (r *PresenceRepository) save(ctx context.Context, id user.ID, at time.Time, left bool) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_presence (user_id, last_seen_at, has_left) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at, has_left = EXCLUDED.has_left`,
		string(id), formatTime(at), left)
	return err
}

func (r *PresenceRepository) FindAll(ctx context.Context) (map[user.ID]user.Presence, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT user_id, last_seen_at, has_left FROM user_presence`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := make(map[user.ID]user.Presence)
	for rows.Next() {
		var id, seen string
		var left bool
		if err := rows.Scan(&id, &seen, &left); err != nil {
			return nil, err
		}
		at, err := parseTime(seen)
		if err != nil {
			return nil, err
		}
		all[user.ID(id)] = user.Presence{LastSeen: at, Left: left}
	}
	return all, rows.Err()
}

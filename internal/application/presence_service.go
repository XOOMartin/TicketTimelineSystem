package application

import (
	"context"
	"time"

	"crud_app/internal/domain/user"
)

// PresenceService records when people are on the site, for the admins'
// Team activity to say who's active.
type PresenceService struct {
	presence user.PresenceRepository
}

func NewPresenceService(presence user.PresenceRepository) *PresenceService {
	return &PresenceService{presence: presence}
}

// Seen records that u has the site open now.
func (s *PresenceService) Seen(ctx context.Context, u *user.User, now time.Time) error {
	return s.presence.Seen(ctx, u.ID(), now)
}

// Left records that u closed the site now.
func (s *PresenceService) Left(ctx context.Context, u *user.User, now time.Time) error {
	return s.presence.Left(ctx, u.ID(), now)
}

// All returns when everyone was last on the site; someone never seen isn't
// in it.
func (s *PresenceService) All(ctx context.Context) (map[user.ID]user.Presence, error) {
	return s.presence.FindAll(ctx)
}

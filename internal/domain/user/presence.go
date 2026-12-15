package user

import (
	"context"
	"time"
)

// ActiveWindow is how recently someone must have been seen on the site to
// count as active. An open page (a background tab too) says it's there every
// minute, so this leaves room for a late or throttled one.
const ActiveWindow = 150 * time.Second

// Presence is when someone was last on the site, and whether they've left
// (closed it) since.
type Presence struct {
	LastSeen time.Time
	Left     bool
}

// IsActive reports whether they're on the site now: seen within the active
// window and not left since.
func (p Presence) IsActive(now time.Time) bool {
	return !p.Left && now.Sub(p.LastSeen) < ActiveWindow
}

// PresenceRepository keeps when each user was last on the site.
type PresenceRepository interface {
	// Seen records that the user is on the site at at.
	Seen(ctx context.Context, id ID, at time.Time) error
	// Left records that the user closed the site at at.
	Left(ctx context.Context, id ID, at time.Time) error
	// FindAll returns everyone's presence; someone never seen isn't in it.
	FindAll(ctx context.Context) (map[ID]Presence, error)
}

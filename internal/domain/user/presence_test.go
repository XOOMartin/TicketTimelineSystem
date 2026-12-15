package user

import (
	"testing"
	"time"
)

func TestPresenceIsActive(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		p    Presence
		want bool
	}{
		{"seen just now", Presence{LastSeen: now.Add(-10 * time.Second)}, true},
		{"seen just inside the window", Presence{LastSeen: now.Add(-ActiveWindow + time.Second)}, true},
		{"seen before the window", Presence{LastSeen: now.Add(-ActiveWindow)}, false},
		{"closed the site just now", Presence{LastSeen: now.Add(-10 * time.Second), Left: true}, false},
	} {
		if got := tc.p.IsActive(now); got != tc.want {
			t.Errorf("%s: active = %v, want %v", tc.name, got, tc.want)
		}
	}
}

package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"crud_app/internal/domain/project"
	"crud_app/internal/domain/user"
)

// asUser is a request as RequireUser leaves it, for the given user
func asUser(u *user.User, method, path, key string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	if key != "" {
		r.Header.Set(IdempotencyHeader, key)
	}
	return r.WithContext(context.WithValue(r.Context(), userKey{}, u))
}

func testUser(t *testing.T, name string) *user.User {
	t.Helper()
	u, err := user.New(user.ID(name), name, name+"@example.com", "hash", project.BlackBox, user.RoleMember, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// counting is a handler that makes a "change" and says how many it made
func counting(calls *atomic.Int32, wait <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wait != nil {
			<-wait
		}
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte{'0' + byte(n)})
	})
}

func TestIdempotencyReplaysARepeat(t *testing.T) {
	var calls atomic.Int32
	h := NewIdempotency().Middleware(counting(&calls, nil))
	u := testUser(t, "ana")

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, asUser(u, http.MethodPost, "/checkins/batch", "k1"))
		if w.Code != http.StatusCreated || w.Body.String() != "1" || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("attempt %d: got %d %q %v, want the first answer", i, w.Code, w.Body.String(), w.Header())
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("change made %d times, want 1", calls.Load())
	}
}

func TestIdempotencyRepeatWaitsForTheFirst(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	h := NewIdempotency().Middleware(counting(&calls, release))
	u := testUser(t, "ana")

	var wg sync.WaitGroup
	answers := make([]string, 2)
	for i := range answers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			h.ServeHTTP(w, asUser(u, http.MethodPost, "/timer/stop", "k1"))
			answers[i] = w.Body.String()
		}()
	}
	time.Sleep(50 * time.Millisecond) // both arrive while the first runs
	close(release)
	wg.Wait()
	if calls.Load() != 1 || answers[0] != "1" || answers[1] != "1" {
		t.Fatalf("calls %d, answers %v; want one change, both answered with it", calls.Load(), answers)
	}
}

func TestIdempotencyKeepsChangesApart(t *testing.T) {
	var calls atomic.Int32
	h := NewIdempotency().Middleware(counting(&calls, nil))
	ana, ben := testUser(t, "ana"), testUser(t, "ben")

	for _, r := range []*http.Request{
		asUser(ana, http.MethodPost, "/checkins/batch", "k1"),
		asUser(ana, http.MethodPost, "/checkins/batch", "k2"),          // another key
		asUser(ben, http.MethodPost, "/checkins/batch", "k1"),          // another user
		asUser(ana, http.MethodDelete, "/checkins/1", "k1"),            // another route
		asUser(ana, http.MethodPost, "/checkins/batch", ""),            // no key
		asUser(ana, http.MethodPost, "/checkins/batch", ""),            // no key again
		asUser(ana, http.MethodGet, "/checkins?week=2026-11-09", "k1"), // a load
	} {
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	if calls.Load() != 7 {
		t.Fatalf("changes made %d times, want 7 (none of these is a repeat)", calls.Load())
	}
}

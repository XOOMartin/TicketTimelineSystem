package rest

import (
	"bytes"
	"net/http"
	"sync"
	"time"
)

// IdempotencyHeader names a change the browser may send more than once. Over
// a forwarded port a request now and then hangs, so the page gives up on it
// and sends it again under the same key; the first one may have arrived after
// all, and the key keeps the change from being made twice.
const IdempotencyHeader = "Idempotency-Key"

// How long a change's answer is kept for a repeat. A hung request has been
// seen arriving minutes late, so this is well past that.
const idempotencyTTL = 10 * time.Minute

// A key is the page's random ID; anything longer isn't one
const maxIdempotencyKey = 100

// Idempotency answers a repeated change (same user, same key) with the
// answer the first one got, instead of making the change again. A repeat
// that arrives while the first is still running waits for it.
type Idempotency struct {
	mu      sync.Mutex
	entries map[string]*idempotentEntry
}

type idempotentEntry struct {
	done    chan struct{} // closed once the answer is recorded
	status  int
	header  http.Header
	body    []byte
	expires time.Time
}

func NewIdempotency() *Idempotency {
	return &Idempotency{entries: map[string]*idempotentEntry{}}
}

// Middleware must run after RequireUser: keys are per user, so one person's
// key can never replay another's answer. Loads, and changes sent without a
// key, pass straight through.
func (i *Idempotency) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(IdempotencyHeader)
		u := currentUser(r)
		if r.Method == http.MethodGet || r.Method == http.MethodHead || key == "" || len(key) > maxIdempotencyKey || u == nil {
			next.ServeHTTP(w, r)
			return
		}
		id := string(u.ID()) + "\x00" + r.Method + "\x00" + r.URL.Path + "\x00" + key

		entry, isFirst := i.claim(id)
		if !isFirst {
			select {
			case <-entry.done:
				entry.replay(w)
			case <-r.Context().Done():
				// The page gave up on this one too; nothing to answer
			}
			return
		}

		rec := &recorder{header: http.Header{}, status: http.StatusOK}
		// The answer is recorded even if this handler panics, so a repeat
		// waiting on it isn't stuck
		defer func() {
			i.finish(entry, rec)
			if p := recover(); p != nil {
				panic(p)
			}
		}()
		next.ServeHTTP(rec, r)
		entry.status, entry.header, entry.body = rec.status, rec.header, rec.body.Bytes()
		entry.replay(w)
	})
}

// claim returns the entry for id, and whether this request is the first
// with it (and so the one to make the change). Expired entries go first.
func (i *Idempotency) claim(id string) (*idempotentEntry, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	now := time.Now()
	for k, e := range i.entries {
		if !e.expires.IsZero() && now.After(e.expires) {
			delete(i.entries, k)
		}
	}
	if e, ok := i.entries[id]; ok {
		return e, false
	}
	e := &idempotentEntry{done: make(chan struct{})}
	i.entries[id] = e
	return e, true
}

func (i *Idempotency) finish(e *idempotentEntry, rec *recorder) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if e.header == nil {
		// The handler panicked: answer repeats as the server would have
		e.status, e.header = http.StatusInternalServerError, http.Header{}
	}
	e.expires = time.Now().Add(idempotencyTTL)
	close(e.done)
}

func (e *idempotentEntry) replay(w http.ResponseWriter) {
	for k, v := range e.header {
		w.Header()[k] = v
	}
	w.WriteHeader(e.status)
	_, _ = w.Write(e.body)
}

// recorder keeps a handler's answer, so it can be sent now and to repeats.
// Changes answer with small JSON bodies, so holding them is cheap.
type recorder struct {
	header      http.Header
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = status, true
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	return r.body.Write(b)
}

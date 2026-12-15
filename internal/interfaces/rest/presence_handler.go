package rest

import (
	"net/http"
	"time"

	"github.com/gorilla/mux"

	"crud_app/internal/application"
)

// PresenceHandler hears from open pages that their user is on the site, and
// when it's closed.
type PresenceHandler struct {
	presence *application.PresenceService
}

func NewPresenceHandler(presence *application.PresenceService) *PresenceHandler {
	return &PresenceHandler{presence: presence}
}

// Register expects r to already require a logged-in user.
func (h *PresenceHandler) Register(r *mux.Router) {
	// Every minute from a page that's open and showing
	r.HandleFunc("/presence", h.seen).Methods(http.MethodPost)
	// A beacon from a page that's going away
	r.HandleFunc("/presence/leave", h.left).Methods(http.MethodPost)
}

// RegisterAdmin expects r to already require an admin: who's on the site is
// for admins to see, not the whole team.
func (h *PresenceHandler) RegisterAdmin(r *mux.Router) {
	// Asked for every few seconds by the admin dashboard, so its Active
	// labels keep up without fetching all of Team activity again
	r.HandleFunc("/admin/presence", h.list).Methods(http.MethodGet)
}

// presenceResponse is one person who has been on the site: whether they're
// on it now, and when they last were
type presenceResponse struct {
	ID         string    `json:"id"`
	Active     bool      `json:"active"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

type presenceListResponse struct {
	AsOf    time.Time          `json:"asOf"`
	Members []presenceResponse `json:"members"`
}

func (h *PresenceHandler) list(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	all, err := h.presence.All(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	res := presenceListResponse{AsOf: now, Members: make([]presenceResponse, 0, len(all))}
	for id, p := range all {
		res.Members = append(res.Members, presenceResponse{ID: string(id), Active: p.IsActive(now), LastSeenAt: p.LastSeen})
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *PresenceHandler) seen(w http.ResponseWriter, r *http.Request) {
	if err := h.presence.Seen(r.Context(), currentUser(r), time.Now()); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PresenceHandler) left(w http.ResponseWriter, r *http.Request) {
	if err := h.presence.Left(r.Context(), currentUser(r), time.Now()); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

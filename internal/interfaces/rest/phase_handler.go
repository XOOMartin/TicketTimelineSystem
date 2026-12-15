package rest

import (
	"net/http"

	"github.com/gorilla/mux"

	"crud_app/internal/application"
	"crud_app/internal/domain/worklog"
)

// PhaseHandler serves Maintenance's phases: the table's columns, for admins
// to rename, move, add and remove.
type PhaseHandler struct {
	phases *application.PhaseService
}

func NewPhaseHandler(phases *application.PhaseService) *PhaseHandler {
	return &PhaseHandler{phases: phases}
}

// RegisterAdmin expects r to already require an admin.
func (h *PhaseHandler) RegisterAdmin(r *mux.Router) {
	r.HandleFunc("/admin/phases", h.list).Methods(http.MethodGet)
	r.HandleFunc("/admin/phases", h.save).Methods(http.MethodPut)
	// Back to the built-in six
	r.HandleFunc("/admin/phases", h.reset).Methods(http.MethodDelete)
}

type phasesResponse struct {
	Phases     []phaseOption `json:"phases"`
	Customized bool          `json:"customized"`
}

type phasesRequest struct {
	Phases []phaseOption `json:"phases"`
}

func toPhasesResponse(phases []worklog.PhaseSetting) phasesResponse {
	return phasesResponse{Phases: toPhaseOptions(phases), Customized: worklog.PhasesCustomized()}
}

func (h *PhaseHandler) list(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toPhasesResponse(h.phases.All()))
}

func (h *PhaseHandler) save(w http.ResponseWriter, r *http.Request) {
	var req phasesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	settings := make([]worklog.PhaseSetting, len(req.Phases))
	for i, p := range req.Phases {
		settings[i] = worklog.PhaseSetting{
			Phase: worklog.Phase(p.Value), Label: p.Label, ShortLabel: p.ShortLabel, Hint: p.Hint, Color: p.Color,
			HiddenFor: p.HiddenFor,
		}
	}
	saved, err := h.phases.Save(r.Context(), settings)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPhasesResponse(saved))
}

func (h *PhaseHandler) reset(w http.ResponseWriter, r *http.Request) {
	saved, err := h.phases.Reset(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPhasesResponse(saved))
}

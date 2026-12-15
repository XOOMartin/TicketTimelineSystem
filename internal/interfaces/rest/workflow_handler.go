package rest

import (
	"net/http"

	"github.com/gorilla/mux"

	"crud_app/internal/application"
	"crud_app/internal/domain/worklog"
)

// WorkflowHandler serves Maintenance: each ticket type's steps, for admins
// to change.
type WorkflowHandler struct {
	workflows *application.WorkflowService
}

func NewWorkflowHandler(workflows *application.WorkflowService) *WorkflowHandler {
	return &WorkflowHandler{workflows: workflows}
}

// RegisterAdmin expects r to already require an admin.
func (h *WorkflowHandler) RegisterAdmin(r *mux.Router) {
	r.HandleFunc("/admin/workflows", h.list).Methods(http.MethodGet)
	r.HandleFunc("/admin/workflows/{type}", h.save).Methods(http.MethodPut)
	// Back to the built-in steps
	r.HandleFunc("/admin/workflows/{type}", h.reset).Methods(http.MethodDelete)
	// The types themselves: added, renamed, deleted
	r.HandleFunc("/admin/ticket-types", h.createType).Methods(http.MethodPost)
	r.HandleFunc("/admin/ticket-types/{type}", h.updateType).Methods(http.MethodPut)
	r.HandleFunc("/admin/ticket-types/{type}", h.deleteType).Methods(http.MethodDelete)
}

type workflowsResponse struct {
	Types []typeWorkflowResponse `json:"types"`
}

type typeWorkflowResponse struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	// The repos whose tickets can be this type, by name (e.g. "Spinno next
	// web (frontend)") and by value ("web")
	Repos      []string         `json:"repos"`
	RepoValues []string         `json:"repoValues"`
	BuiltIn    bool             `json:"builtIn"`
	Customized bool             `json:"customized"`
	Workflow   workflowResponse `json:"workflow"`
}

// typeSettingRequest is a ticket type's name and repos; copyFrom (adding only) is
// the type whose steps a new one starts with.
type typeSettingRequest struct {
	Label    string   `json:"label"`
	Repos    []string `json:"repos"`
	CopyFrom string   `json:"copyFrom"`
	Phases   []string `json:"phases"`
}

func (req typeSettingRequest) toCommand() application.TypeCommand {
	return application.TypeCommand{Label: req.Label, Repos: req.Repos, CopyFrom: req.CopyFrom, Phases: req.Phases}
}

// workflowRequest is a type's new steps; a review-back after the leads'
// changes (redo) always follows the original steps, so it isn't sent.
type workflowRequest struct {
	First []flowStepResponse `json:"first"`
	Again []flowStepResponse `json:"again"`
	// The phases the type uses, saved with its steps; absent: unchanged
	Phases []string `json:"phases"`
}

func (req workflowRequest) toWorkflow() worklog.Workflow {
	steps := func(in []flowStepResponse) []worklog.FlowStep {
		out := make([]worklog.FlowStep, len(in))
		for i, s := range in {
			out[i] = worklog.FlowStep{
				Key: s.Key, Label: s.Label, Who: s.Who, Kind: worklog.StepKind(s.Kind), Phase: worklog.Phase(s.Phase),
				Hint: s.Hint, ChangesTo: s.ChangesTo, ChangesNewRound: s.ChangesNewRound,
				ChangesRestart: s.ChangesRestart, ApproveLabel: s.ApproveLabel,
			}
		}
		return out
	}
	return worklog.Workflow{First: steps(req.First), Again: steps(req.Again)}
}

func toTypeWorkflowResponse(tw application.TypeWorkflow) typeWorkflowResponse {
	repos, values := []string{}, []string{}
	for _, r := range tw.Setting.Repos {
		repos = append(repos, r.Label())
		values = append(values, string(r))
	}
	return typeWorkflowResponse{
		Type: string(tw.Type), Label: tw.Setting.Label, Repos: repos, RepoValues: values,
		BuiltIn: tw.Setting.BuiltIn, Customized: tw.Customized, Workflow: toWorkflowResponse(tw.Workflow),
	}
}

func (h *WorkflowHandler) list(w http.ResponseWriter, r *http.Request) {
	res := workflowsResponse{Types: []typeWorkflowResponse{}}
	for _, tw := range h.workflows.All() {
		res.Types = append(res.Types, toTypeWorkflowResponse(tw))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *WorkflowHandler) save(w http.ResponseWriter, r *http.Request) {
	var req workflowRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	// BlackBox's steps are its phases: only which it uses is saved
	if mux.Vars(r)["type"] == worklog.BlackBoxKey {
		if err := h.workflows.SaveBlackBoxPhases(r.Context(), req.Phases); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	tw, err := h.workflows.Save(r.Context(), mux.Vars(r)["type"], req.toWorkflow(), req.Phases)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTypeWorkflowResponse(tw))
}

func (h *WorkflowHandler) reset(w http.ResponseWriter, r *http.Request) {
	tw, err := h.workflows.Reset(r.Context(), mux.Vars(r)["type"])
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTypeWorkflowResponse(tw))
}

func (h *WorkflowHandler) createType(w http.ResponseWriter, r *http.Request) {
	var req typeSettingRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tw, err := h.workflows.CreateType(r.Context(), req.toCommand())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTypeWorkflowResponse(tw))
}

func (h *WorkflowHandler) updateType(w http.ResponseWriter, r *http.Request) {
	var req typeSettingRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tw, err := h.workflows.UpdateType(r.Context(), mux.Vars(r)["type"], req.toCommand())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTypeWorkflowResponse(tw))
}

func (h *WorkflowHandler) deleteType(w http.ResponseWriter, r *http.Request) {
	if err := h.workflows.DeleteType(r.Context(), mux.Vars(r)["type"]); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

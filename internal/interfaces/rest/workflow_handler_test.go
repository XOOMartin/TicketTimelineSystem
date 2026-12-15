package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"crud_app/internal/application"
	"crud_app/internal/domain/project"
	"crud_app/internal/domain/worklog"
)

type memoryWorkflows map[worklog.TicketType]worklog.Workflow

func (m memoryWorkflows) FindAll(context.Context) (map[worklog.TicketType]worklog.Workflow, error) {
	all := map[worklog.TicketType]worklog.Workflow{}
	for t, w := range m {
		all[t] = w
	}
	return all, nil
}

func (m memoryWorkflows) Save(_ context.Context, t worklog.TicketType, w worklog.Workflow, _ time.Time) error {
	m[t] = w
	return nil
}

func (m memoryWorkflows) Delete(_ context.Context, t worklog.TicketType) error {
	delete(m, t)
	return nil
}

type memoryTypes struct {
	saved []worklog.TypeSetting
	used  map[worklog.TicketType]bool
}

func (m *memoryTypes) FindAll(context.Context) ([]worklog.TypeSetting, error) { return m.saved, nil }

func (m *memoryTypes) SaveAll(_ context.Context, types []worklog.TypeSetting, _ time.Time) error {
	m.saved = types
	return nil
}

func (m *memoryTypes) IsUsed(_ context.Context, t worklog.TicketType, _ project.Repo) (bool, error) {
	return m.used[t], nil
}

func TestWorkflowHandler(t *testing.T) {
	t.Cleanup(func() { worklog.UseWorkflows(nil) })
	r := mux.NewRouter()
	NewWorkflowHandler(application.NewWorkflowService(memoryWorkflows{}, &memoryTypes{}, &memoryPhases{used: map[worklog.Phase]bool{}})).RegisterAdmin(r)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}

	saved := `{"first":[
		{"key":"draft","label":"Draft","kind":"work","phase":"investigation"},
		{"key":"check","label":"Lead check","who":"Leads","kind":"review","phase":"review","changesTo":"draft"}
	],"again":[]}`
	if rec := call(http.MethodPut, "/admin/workflows/review", saved); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if w := worklog.WorkflowOf(worklog.TypeReview); len(w.First) != 2 || w.First[0].Who != "You" {
		t.Fatalf("in use after save: %+v", w.First)
	}
	// The options the forms use have the new steps
	if got := toOptionsResponse().Workflows["review"].First; len(got) != 2 || got[1].Label != "Lead check" {
		t.Errorf("options: %+v", got)
	}

	var list workflowsResponse
	if err := json.Unmarshal(call(http.MethodGet, "/admin/workflows", "").Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, tw := range list.Types {
		if tw.Customized != (tw.Type == "review") {
			t.Errorf("%s customized = %v", tw.Type, tw.Customized)
		}
	}

	bad := `{"first":[{"key":"r","label":"Review","kind":"review","phase":"review","changesNewRound":true}]}`
	if rec := call(http.MethodPut, "/admin/workflows/review", bad); rec.Code != http.StatusBadRequest {
		t.Errorf("review-back without its steps: %d", rec.Code)
	}
	if rec := call(http.MethodPut, "/admin/workflows/lunch", saved); rec.Code != http.StatusNotFound {
		t.Errorf("unknown type: %d", rec.Code)
	}

	if rec := call(http.MethodDelete, "/admin/workflows/review", ""); rec.Code != http.StatusOK {
		t.Fatalf("reset: %d", rec.Code)
	}
	if worklog.IsCustomized(worklog.TypeReview) {
		t.Error("still customized after reset")
	}
}

func TestTicketTypes(t *testing.T) {
	t.Cleanup(func() {
		worklog.UseWorkflows(nil)
		worklog.UseTypes(nil)
	})
	types := &memoryTypes{used: map[worklog.TicketType]bool{}}
	r := mux.NewRouter()
	NewWorkflowHandler(application.NewWorkflowService(memoryWorkflows{}, types, &memoryPhases{used: map[worklog.Phase]bool{}})).RegisterAdmin(r)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}

	// Added, its steps a copy of Implementation's
	rec := call(http.MethodPost, "/admin/ticket-types", `{"label":"Bug fix","repos":["backend","web"],"copyFrom":"implementation"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created typeWorkflowResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Type != "bug_fix" || created.BuiltIn || len(created.Workflow.First) != len(worklog.WorkflowOf(worklog.TypeImplementation).First) {
		t.Fatalf("created: %+v", created)
	}
	// The forms offer it for backend and web tickets, after the built-in ones
	if got := worklog.TypesFor(project.RepoWeb); len(got) != 3 || got[2] != "bug_fix" {
		t.Errorf("web types: %v", got)
	}
	if _, ok := toOptionsResponse().Workflows["bug_fix"]; !ok {
		t.Error("the options have no steps for the new type")
	}
	if _, err := worklog.ParseType(project.RepoBackend, "bug_fix"); err != nil {
		t.Errorf("a backend ticket can't be a bug fix: %v", err)
	}
	if _, err := worklog.ParseType(project.RepoSpec, "bug_fix"); err == nil {
		t.Error("a spec ticket shouldn't be a bug fix")
	}

	// A starter's steps when copying none; the same name twice is refused
	if rec := call(http.MethodPost, "/admin/ticket-types", `{"label":"Chore","repos":["spec"]}`); rec.Code != http.StatusCreated {
		t.Errorf("create a starter: %d %s", rec.Code, rec.Body)
	}
	if rec := call(http.MethodPost, "/admin/ticket-types", `{"label":"bug fix","repos":["web"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("same name: %d", rec.Code)
	}
	if rec := call(http.MethodPost, "/admin/ticket-types", `{"label":"No repo","repos":[]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no repo: %d", rec.Code)
	}

	// Renamed; a built-in one renamed keeps its repos
	if rec := call(http.MethodPut, "/admin/ticket-types/bug_fix", `{"label":"Bugfix","repos":["web"]}`); rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if worklog.TicketType("bug_fix").Label() != "Bugfix" || len(worklog.TypesFor(project.RepoBackend)) != 2 {
		t.Error("the update isn't in use")
	}
	if rec := call(http.MethodPut, "/admin/ticket-types/review", `{"label":"Code review","repos":["spec"]}`); rec.Code != http.StatusOK {
		t.Fatalf("rename built-in: %d %s", rec.Code, rec.Body)
	}
	if worklog.TypeReview.Label() != "Code review" || len(worklog.TypesFor(project.RepoSpec)) != 3 {
		t.Errorf("built-in: %q, spec types %v", worklog.TypeReview.Label(), worklog.TypesFor(project.RepoSpec))
	}

	// Deleting: never a built-in one, nor one tickets have
	if rec := call(http.MethodDelete, "/admin/ticket-types/review", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("delete built-in: %d", rec.Code)
	}
	types.used["bug_fix"] = true
	if rec := call(http.MethodDelete, "/admin/ticket-types/bug_fix", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("delete used: %d", rec.Code)
	}
	types.used["bug_fix"] = false
	if rec := call(http.MethodDelete, "/admin/ticket-types/bug_fix", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if worklog.IsType("bug_fix") || worklog.IsCustomized("bug_fix") {
		t.Error("the deleted type is still in use")
	}
}

// A type's phases are picked when it's made, and saved with its steps
func TestTypePhasesWithSteps(t *testing.T) {
	t.Cleanup(func() {
		worklog.UsePhases(nil)
		worklog.UseTypes(nil)
		worklog.UseWorkflows(nil)
	})
	phases := &memoryPhases{used: map[worklog.Phase]bool{}}
	r := mux.NewRouter()
	NewWorkflowHandler(application.NewWorkflowService(memoryWorkflows{}, &memoryTypes{}, phases)).RegisterAdmin(r)
	call := func(method, path, body string) int {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code >= 300 {
			t.Logf("%s %s: %s", method, path, rec.Body)
		}
		return rec.Code
	}

	// Made with coding, testing and review: its blank steps go in them
	if code := call(http.MethodPost, "/admin/ticket-types",
		`{"label":"Bug Fix","repos":["spec"],"phases":["coding","testing","review"]}`); code != http.StatusCreated {
		t.Fatalf("create: %d", code)
	}
	if got := worklog.PhasesFor("bug_fix"); !slices.Equal(got, []worklog.Phase{worklog.PhaseCoding, worklog.PhaseTesting, worklog.PhaseReview}) {
		t.Errorf("Bug Fix's phases: %v", got)
	}
	if w := worklog.WorkflowOf("bug_fix"); w.First[0].Phase != worklog.PhaseCoding || w.First[1].Phase != worklog.PhaseReview {
		t.Errorf("starter steps: %+v", w.First)
	}
	// Other types keep every phase
	if len(worklog.PhasesFor("implementation")) != 6 {
		t.Error("implementation lost phases")
	}
	// A copy whose steps need a phase not picked is refused
	if code := call(http.MethodPost, "/admin/ticket-types",
		`{"label":"Hotfix","repos":["web"],"copyFrom":"implementation","phases":["coding"]}`); code != http.StatusBadRequest {
		t.Errorf("copy missing phases: %d", code)
	}

	// Steps and phases together: Work moves to testing as coding goes off
	steps := `{"first":[{"key":"work","label":"Work","kind":"work","phase":"testing"},
		{"key":"review","label":"Review","who":"Reviewer","kind":"review","phase":"review","changesTo":"work"}],
		"again":[],"phases":["testing","review"]}`
	if code := call(http.MethodPut, "/admin/workflows/bug_fix", steps); code != http.StatusOK {
		t.Fatalf("save with phases: %d", code)
	}
	if got := worklog.PhasesFor("bug_fix"); len(got) != 2 {
		t.Errorf("after save: %v", got)
	}
	// A step left in a phase going off is refused
	stuck := strings.Replace(steps, `"phases":["testing","review"]`, `"phases":["review"]`, 1)
	if code := call(http.MethodPut, "/admin/workflows/bug_fix", stuck); code != http.StatusBadRequest {
		t.Errorf("step in a phase going off: %d", code)
	}

	// BlackBox: only which phases; the built-in ones stay
	if code := call(http.MethodPut, "/admin/workflows/blackbox", `{"phases":["investigation"]}`); code != http.StatusBadRequest {
		t.Errorf("BlackBox without built-ins: %d", code)
	}
	if code := call(http.MethodPut, "/admin/workflows/blackbox",
		`{"phases":["investigation","confirmation","planning","coding","testing","review"]}`); code != http.StatusNoContent {
		t.Errorf("BlackBox: %d", code)
	}
}

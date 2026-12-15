package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"crud_app/internal/application"
	"crud_app/internal/domain/worklog"
)

type memoryPhases struct {
	saved []worklog.PhaseSetting
	used  map[worklog.Phase]bool
}

func (m *memoryPhases) FindAll(context.Context) ([]worklog.PhaseSetting, error) { return m.saved, nil }

func (m *memoryPhases) SaveAll(_ context.Context, phases []worklog.PhaseSetting, _ time.Time) error {
	m.saved = phases
	return nil
}

func (m *memoryPhases) IsUsed(_ context.Context, p worklog.Phase) (bool, error) {
	return m.used[p], nil
}

func TestPhaseHandler(t *testing.T) {
	t.Cleanup(func() { worklog.UsePhases(nil) })
	repo := &memoryPhases{used: map[worklog.Phase]bool{}}
	r := mux.NewRouter()
	NewPhaseHandler(application.NewPhaseService(repo)).RegisterAdmin(r)
	call := func(method, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/admin/phases", strings.NewReader(body)))
		return rec
	}
	builtIn := `{"value":"investigation","label":"Spec"},{"value":"confirmation","label":"Confirmation"},
		{"value":"planning","label":"Planning"},{"value":"coding","label":"Coding"},{"value":"testing","label":"Testing"},
		{"value":"review","label":"Review"}`

	if rec := call(http.MethodPut, `{"phases":[`+builtIn+`,{"value":"deploy","label":"Deploy"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if got := worklog.Phases(); len(got) != 7 || got[6] != "deploy" {
		t.Fatalf("in use: %v", got)
	}
	// The forms' options have the added phase
	if opts := toOptionsResponse().Phases; len(opts) != 7 || opts[6].Label != "Deploy" || opts[6].BuiltIn {
		t.Errorf("options: %+v", opts)
	}

	// A built-in phase can't be removed
	if rec := call(http.MethodPut, `{"phases":[{"value":"investigation","label":"Spec"}]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("removing built-ins: %d", rec.Code)
	}
	// Nor an added one with time on it, nor can it be reset away
	repo.used["deploy"] = true
	if rec := call(http.MethodPut, `{"phases":[`+builtIn+`]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("removing a used phase: %d", rec.Code)
	}
	if rec := call(http.MethodDelete, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("resetting with a used phase: %d", rec.Code)
	}
	// Unused, it can
	repo.used["deploy"] = false
	if rec := call(http.MethodDelete, ""); rec.Code != http.StatusOK || worklog.PhasesCustomized() {
		t.Errorf("reset: %d, customized %v", rec.Code, worklog.PhasesCustomized())
	}
}

// A phase can't be hidden from a type whose steps put time in it
func TestPhaseHiddenFromStepsType(t *testing.T) {
	t.Cleanup(func() { worklog.UsePhases(nil) })
	r := mux.NewRouter()
	NewPhaseHandler(application.NewPhaseService(&memoryPhases{used: map[worklog.Phase]bool{}})).RegisterAdmin(r)
	put := func(codingHiddenFor string) int {
		body := `{"phases":[{"value":"investigation","label":"Spec"},{"value":"confirmation","label":"Confirmation"},
			{"value":"planning","label":"Planning"},{"value":"coding","label":"Coding","hiddenFor":[` + codingHiddenFor + `]},
			{"value":"testing","label":"Testing"},{"value":"review","label":"Review"}]}`
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/admin/phases", strings.NewReader(body)))
		return rec.Code
	}
	if code := put(`"implementation"`); code != http.StatusBadRequest {
		t.Errorf("coding hidden from implementation: %d", code)
	}
	if code := put(`"investigation"`); code != http.StatusOK {
		t.Errorf("coding hidden from investigation: %d", code)
	}
	if got := worklog.PhasesFor("investigation"); slices.Contains(got, worklog.PhaseCoding) {
		t.Errorf("investigation still codes: %v", got)
	}
}

// Switching a phase off for a type whose step logs time there, as the
// Phases page saves it: the phases (the phase still on), the step moved to
// another phase, then the phases with it off
func TestPhaseOffMovingStepTime(t *testing.T) {
	t.Cleanup(func() {
		worklog.UsePhases(nil)
		worklog.UseTypes(nil)
		worklog.UseWorkflows(nil)
	})
	phases := &memoryPhases{used: map[worklog.Phase]bool{}}
	r := mux.NewRouter()
	NewPhaseHandler(application.NewPhaseService(phases)).RegisterAdmin(r)
	NewWorkflowHandler(application.NewWorkflowService(memoryWorkflows{}, &memoryTypes{}, phases)).RegisterAdmin(r)
	call := func(method, path, body string) int {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code >= 300 {
			t.Logf("%s %s: %s", method, path, rec.Body)
		}
		return rec.Code
	}
	// A blank start: its Work step logs time in the first phase
	if code := call(http.MethodPost, "/admin/ticket-types", `{"label":"Bug Fix","repos":["spec"]}`); code != http.StatusCreated {
		t.Fatalf("create: %d", code)
	}
	phasesWith := func(specHiddenFor string) string {
		return `{"phases":[{"value":"investigation","label":"Check Spec","hiddenFor":[` + specHiddenFor + `]},
			{"value":"confirmation","label":"Confirmation"},{"value":"planning","label":"Planning"},
			{"value":"coding","label":"Coding"},{"value":"testing","label":"Testing"},{"value":"review","label":"Review"}]}`
	}
	// Straight off: refused, Work logs time there
	if code := call(http.MethodPut, "/admin/phases", phasesWith(`"bug_fix"`)); code != http.StatusBadRequest {
		t.Fatalf("off with the step there: %d", code)
	}
	moved := `{"first":[{"key":"work","label":"Work","kind":"work","phase":"coding"},
		{"key":"review","label":"Review","who":"Reviewer","kind":"review","phase":"review","changesTo":"work"}],"again":[]}`
	for i, c := range []struct{ method, path, body string }{
		{http.MethodPut, "/admin/phases", phasesWith(``)},
		{http.MethodPut, "/admin/workflows/bug_fix", moved},
		{http.MethodPut, "/admin/phases", phasesWith(`"bug_fix"`)},
	} {
		if code := call(c.method, c.path, c.body); code != http.StatusOK {
			t.Fatalf("save %d: %d", i+1, code)
		}
	}
	if slices.Contains(worklog.PhasesFor("bug_fix"), worklog.PhaseInvestigation) {
		t.Error("Bug Fix still uses Check Spec")
	}
	if got := worklog.WorkflowOf("bug_fix").First[0].Phase; got != worklog.PhaseCoding {
		t.Errorf("Work logs time in %q, want coding", got)
	}
}

package worklog

import (
	"errors"
	"slices"
	"testing"
)

func TestUsePhases(t *testing.T) {
	t.Cleanup(func() { UsePhases(nil) })
	if PhasesCustomized() || len(Phases()) != 6 {
		t.Fatal("the built-in six should be in use at first")
	}

	settings := DefaultPhaseSettings()
	settings[3].Label, settings[3].ShortLabel = "Implementation", "Impl"
	added := PhaseSetting{Phase: "deploy", Label: "Deploy", ShortLabel: "Deploy", Color: "#123456"}
	// Deploy after testing, before review
	settings = slices.Insert(settings, 5, added)
	got, err := ValidatePhases(settings)
	if err != nil {
		t.Fatal(err)
	}
	UsePhases(got)

	want := []Phase{PhaseInvestigation, PhaseConfirmation, PhasePlanning, PhaseCoding, PhaseTesting, "deploy", PhaseReview}
	if !slices.Equal(Phases(), want) {
		t.Fatalf("Phases() = %v, want %v", Phases(), want)
	}
	if PhaseCoding.Label() != "Implementation" || PhaseCoding.ShortLabel() != "Impl" || Phase("deploy").Color() != "#123456" {
		t.Error("the settings should be in use")
	}
	// Testing now moves on to the added phase, which moves on to review
	if PhaseTesting.Next() != "deploy" || Phase("deploy").Next() != PhaseReview {
		t.Errorf("after testing: %q, after deploy: %q", PhaseTesting.Next(), Phase("deploy").Next())
	}
	// BlackBox tickets get the added phase as a step
	if w := BlackBoxWorkflow(); len(w.First) != 7 || w.First[5].Key != "deploy" || w.First[5].Kind != StepWork {
		t.Errorf("BlackBox steps: %+v", w.First)
	}
	// A renamed phase's old name still imports; the new one does too
	for _, name := range []string{"Coding (Implementation)", "Coding", "Implementation", "deploy", "Deploy"} {
		if _, err := ParsePhase(name); err != nil {
			t.Errorf("ParsePhase(%q): %v", name, err)
		}
	}

	UsePhases(nil)
	if PhasesCustomized() || PhaseCoding.Label() != "Coding (Implementation)" {
		t.Error("resetting should bring back the built-in six")
	}
	if _, err := ParsePhase("deploy"); err == nil {
		t.Error("a phase no longer in use shouldn't parse")
	}
}

func TestValidatePhases(t *testing.T) {
	if _, err := ValidatePhases(DefaultPhaseSettings()); err != nil {
		t.Fatalf("built-in phases: %v", err)
	}
	// A blank short name is the name; a blank colour a default
	got, err := ValidatePhases(append(DefaultPhaseSettings(), PhaseSetting{Phase: "qa", Label: " QA "}))
	if err != nil {
		t.Fatal(err)
	}
	if qa := got[6]; qa.Label != "QA" || qa.ShortLabel != "QA" || qa.Color == "" {
		t.Errorf("tidied: %+v", qa)
	}

	with := func(change func([]PhaseSetting) []PhaseSetting) []PhaseSetting {
		return change(DefaultPhaseSettings())
	}
	for name, phases := range map[string][]PhaseSetting{
		"built-in removed": with(func(s []PhaseSetting) []PhaseSetting { return s[1:] }),
		"same key":         with(func(s []PhaseSetting) []PhaseSetting { return append(s, PhaseSetting{Phase: "coding", Label: "X"}) }),
		"same name":        with(func(s []PhaseSetting) []PhaseSetting { return append(s, PhaseSetting{Phase: "x", Label: "testing"}) }),
		"no name":          with(func(s []PhaseSetting) []PhaseSetting { return append(s, PhaseSetting{Phase: "x", Label: " "}) }),
		"bad key":          with(func(s []PhaseSetting) []PhaseSetting { return append(s, PhaseSetting{Phase: "Bad Key", Label: "X"}) }),
		"bad colour": with(func(s []PhaseSetting) []PhaseSetting {
			return append(s, PhaseSetting{Phase: "x", Label: "X", Color: "blue"})
		}),
		"short too long": with(func(s []PhaseSetting) []PhaseSetting {
			return append(s, PhaseSetting{Phase: "x", Label: "X", ShortLabel: "a very long short name"})
		}),
	} {
		if _, err := ValidatePhases(phases); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}

func TestPhasesPerType(t *testing.T) {
	t.Cleanup(func() { UsePhases(nil) })
	settings := DefaultPhaseSettings()
	// Deploy for implementations only; investigations don't code
	settings = append(settings, PhaseSetting{Phase: "deploy", Label: "Deploy",
		HiddenFor: []string{BlackBoxKey, "investigation", "integration_testing", "review"}})
	settings[3].HiddenFor = []string{"investigation"}
	got, err := ValidatePhases(settings)
	if err != nil {
		t.Fatal(err)
	}
	UsePhases(got)

	if p := PhasesFor("implementation"); len(p) != 7 || p[6] != "deploy" {
		t.Errorf("implementation: %v", p)
	}
	if p := PhasesFor("investigation"); slices.Contains(p, PhaseCoding) || slices.Contains(p, "deploy") {
		t.Errorf("investigation: %v", p)
	}
	// BlackBox goes through its own phases: review stays last, no deploy
	if PhaseReview.Next() != "" || len(BlackBoxWorkflow().First) != 6 {
		t.Errorf("BlackBox: after review %q, %d steps", PhaseReview.Next(), len(BlackBoxWorkflow().First))
	}
	// Implementation's steps code; hiding coding from it is refused
	impl := WorkflowOf(TypeImplementation)
	if err := CheckStepPhases(TypeImplementation, impl, got); err != nil {
		t.Errorf("implementation's steps: %v", err)
	}
	got[3].HiddenFor = []string{"implementation"}
	if err := CheckStepPhases(TypeImplementation, impl, got); !errors.Is(err, ErrInvalid) {
		t.Errorf("coding hidden from implementation: %v", err)
	}

	for name, hidden := range map[string][]string{
		"built-in hidden from BlackBox": {BlackBoxKey},
		"used by nobody":                append(typeKeys(), "unknown"),
	} {
		bad := DefaultPhaseSettings()
		bad[0].HiddenFor = hidden
		if _, err := ValidatePhases(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	// Unknown keys are dropped
	odd := DefaultPhaseSettings()
	odd[0].HiddenFor = []string{"nonsense"}
	if v, err := ValidatePhases(odd); err != nil || v[0].HiddenFor != nil {
		t.Errorf("unknown key: %v, %v", v[0].HiddenFor, err)
	}
}

func TestPhasesForNewType(t *testing.T) {
	t.Cleanup(func() { UsePhases(nil) })
	settings := append(DefaultPhaseSettings(), PhaseSetting{Phase: "deploy", Label: "Deploy",
		HiddenFor: []string{BlackBoxKey, "investigation", "integration_testing", "review"}})
	// A copy of implementation uses deploy; a starter doesn't
	copied := PhasesForNewType(settings, "bug_fix", TypeImplementation, WorkflowOf(TypeImplementation))
	if !copied[6].IsUsedBy("bug_fix") {
		t.Error("a copy of implementation should use deploy")
	}
	starter := PhasesForNewType(settings, "chore", "", StarterWorkflow(nil))
	if starter[6].IsUsedBy("chore") || !starter[0].IsUsedBy("chore") {
		t.Errorf("starter: deploy used %v, spec used %v", starter[6].IsUsedBy("chore"), starter[0].IsUsedBy("chore"))
	}
	if gone := PhasesWithoutType(starter, "chore"); !slices.Equal(gone[6].HiddenFor, settings[6].HiddenFor) {
		t.Errorf("after deleting chore: %v", gone[6].HiddenFor)
	}
}

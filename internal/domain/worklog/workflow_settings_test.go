package worklog

import (
	"errors"
	"testing"

	"crud_app/internal/domain/project"
)

func TestUseWorkflows(t *testing.T) {
	t.Cleanup(func() { UseWorkflows(nil) })
	steps := []FlowStep{
		{Key: "draft", Label: "Draft", Who: you, Kind: StepWork, Phase: PhaseInvestigation},
		{Key: "check", Label: "Check", Who: "Lead", Kind: StepReview, Phase: PhaseReview},
	}
	UseWorkflows(map[TicketType]Workflow{TypeReview: {First: steps}})

	if !IsCustomized(TypeReview) || IsCustomized(TypeImplementation) {
		t.Fatal("only the changed type should be customized")
	}
	w := WorkflowOf(TypeReview)
	if len(w.First) != 2 || w.First[1].Key != "check" || w.Redo[0].Key != "redo_draft" {
		t.Fatalf("WorkflowOf(review) = %+v", w)
	}
	// The other types keep their built-in steps
	if got, want := len(WorkflowOf(TypeImplementation).First), len(DefaultWorkflowOf(TypeImplementation).First); got != want {
		t.Errorf("implementation has %d steps, want the built-in %d", got, want)
	}
	// Moving on uses the changed steps: after the last, the ticket is done
	key := TicketKey{Project: project.SPinno, Repo: project.RepoWeb, Number: "7"}
	if p, err := AfterStep("ana", key, TypeReview, 1, "draft"); err != nil || p.FlowStep != "check" {
		t.Errorf("after draft: %+v, %v; want check", p, err)
	}
	// Changing what's returned doesn't change what's in use
	w.First[0].Label = "changed"
	if WorkflowOf(TypeReview).First[0].Label != "Draft" {
		t.Error("WorkflowOf handed out the steps in use")
	}

	UseWorkflows(nil)
	if IsCustomized(TypeReview) || WorkflowOf(TypeReview).First[0].Key != "draft" ||
		len(WorkflowOf(TypeReview).First) != len(DefaultWorkflowOf(TypeReview).First) {
		t.Error("resetting should bring back the built-in steps")
	}
}

func TestValidateWorkflow(t *testing.T) {
	work := func(key string) FlowStep {
		return FlowStep{Key: key, Label: "Work " + key, Kind: StepWork, Phase: PhaseCoding}
	}
	review := func(key string) FlowStep {
		return FlowStep{Key: key, Label: "Review " + key, Kind: StepReview, Phase: PhaseReview}
	}

	// Every built-in workflow is valid
	for _, tt := range Types() {
		if _, err := ValidateWorkflow(DefaultWorkflowOf(tt)); err != nil {
			t.Errorf("built-in %s: %v", tt, err)
		}
	}

	// Tidied: blank "who" is You, review settings dropped from work
	w := work("a")
	w.Who, w.ChangesRestart, w.ApproveLabel = "  ", true, "Done"
	got, err := ValidateWorkflow(Workflow{First: []FlowStep{w}})
	if err != nil {
		t.Fatal(err)
	}
	if s := got.First[0]; s.Who != you || s.ChangesRestart || s.ApproveLabel != "" {
		t.Errorf("tidied step = %+v", s)
	}

	back := review("r")
	back.ChangesTo = "a"
	selfBack := review("r")
	selfBack.ChangesTo = "r"
	ahead := review("r")
	ahead.ChangesTo = "z"
	newRound := review("r")
	newRound.ChangesNewRound = true
	both := review("r")
	both.ChangesNewRound, both.ChangesRestart = true, true
	badKey := work("Bad Key")
	redoKey := work("redo_a")
	noLabel := work("a")
	noLabel.Label = " "
	badPhase := work("a")
	badPhase.Phase = "lunch"

	for name, c := range map[string]struct {
		w  Workflow
		ok bool
	}{
		"back to an earlier step":       {Workflow{First: []FlowStep{work("a"), back}}, true},
		"review-back with steps":        {Workflow{First: []FlowStep{work("a"), newRound}, Again: []FlowStep{work("b")}}, true},
		"no steps":                      {Workflow{}, false},
		"back to itself":                {Workflow{First: []FlowStep{work("a"), selfBack}}, false},
		"back to a later step":          {Workflow{First: []FlowStep{ahead, work("z")}}, false},
		"review-back without its steps": {Workflow{First: []FlowStep{work("a"), newRound}}, false},
		"two results":                   {Workflow{First: []FlowStep{work("a"), both}, Again: []FlowStep{work("b")}}, false},
		"same key twice":                {Workflow{First: []FlowStep{work("a"), work("a")}}, false},
		"bad key":                       {Workflow{First: []FlowStep{badKey}}, false},
		"redo key":                      {Workflow{First: []FlowStep{redoKey}}, false},
		"no name":                       {Workflow{First: []FlowStep{noLabel}}, false},
		"unknown phase":                 {Workflow{First: []FlowStep{badPhase}}, false},
	} {
		_, err := ValidateWorkflow(c.w)
		if c.ok && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !c.ok && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}

package worklog

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// An admin can change a ticket type's steps (Maintenance). The changed
// workflows are kept by a WorkflowRepository and put in use with
// UseWorkflows; a type nobody changed keeps its built-in steps.

// WorkflowRepository keeps the workflows admins changed, by type.
type WorkflowRepository interface {
	FindAll(ctx context.Context) (map[TicketType]Workflow, error)
	Save(ctx context.Context, t TicketType, w Workflow, at time.Time) error
	// Delete puts the type back to its built-in steps.
	Delete(ctx context.Context, t TicketType) error
}

// customWorkflows are the changed workflows in use, read by every request.
var customWorkflows = struct {
	sync.RWMutex
	byType map[TicketType]Workflow
}{}

// UseWorkflows puts the changed workflows in use, replacing the ones before.
func UseWorkflows(byType map[TicketType]Workflow) {
	copied := make(map[TicketType]Workflow, len(byType))
	for t, w := range byType {
		copied[t] = Workflow{First: cloneSteps(w.First), Again: cloneSteps(w.Again)}
	}
	customWorkflows.Lock()
	defer customWorkflows.Unlock()
	customWorkflows.byType = copied
}

// IsCustomized reports whether an admin changed the type's steps.
func IsCustomized(t TicketType) bool {
	customWorkflows.RLock()
	defer customWorkflows.RUnlock()
	_, ok := customWorkflows.byType[t]
	return ok
}

// DefaultWorkflowOf is the type's built-in steps.
func DefaultWorkflowOf(t TicketType) Workflow {
	w := workflows[t]
	return Workflow{First: cloneSteps(w.First), Again: cloneSteps(w.Again), Redo: redoOf(w.First)}
}

func cloneSteps(steps []FlowStep) []FlowStep {
	if steps == nil {
		return nil
	}
	return append([]FlowStep(nil), steps...)
}

// Limits on what an admin can type for a step, so the forms stay readable.
const (
	maxSteps       = 20
	maxLabelLen    = 60
	maxWhoLen      = 80
	maxHintLen     = 300
	maxApproveLen  = 30
	maxStepKeyLen  = 40
	defaultApprove = "Approved"
)

var stepKeyPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// ValidateWorkflow checks the steps an admin gave a type and returns them
// tidied: text trimmed, and the review settings cleared from steps that
// aren't reviews. Redo is worked out from First, so any given is ignored.
func ValidateWorkflow(w Workflow) (Workflow, error) {
	if len(w.First) == 0 {
		return Workflow{}, fmt.Errorf("%w: the original work needs at least one step", ErrInvalid)
	}
	first, err := validateRound("Original work", w.First, len(w.Again) > 0)
	if err != nil {
		return Workflow{}, err
	}
	again, err := validateRound("Review-back", w.Again, len(w.Again) > 0)
	if err != nil {
		return Workflow{}, err
	}
	return Workflow{First: first, Again: again}, nil
}

func validateRound(name string, steps []FlowStep, hasAgain bool) ([]FlowStep, error) {
	if len(steps) > maxSteps {
		return nil, fmt.Errorf("%w: %s can have at most %d steps", ErrInvalid, name, maxSteps)
	}
	tidy := make([]FlowStep, 0, len(steps))
	seen := map[string]int{}
	for i, s := range steps {
		n := i + 1
		s.Key = strings.TrimSpace(s.Key)
		s.Label = strings.TrimSpace(s.Label)
		s.Who = strings.TrimSpace(s.Who)
		s.Hint = strings.TrimSpace(s.Hint)
		s.ApproveLabel = strings.TrimSpace(s.ApproveLabel)
		s.ChangesTo = strings.TrimSpace(s.ChangesTo)
		// Only BlackBox's confirmation waits for a reply
		s.WaitLabel = ""

		switch {
		case s.Key == "" || len(s.Key) > maxStepKeyLen || !stepKeyPattern.MatchString(s.Key):
			return nil, fmt.Errorf("%w: %s step %d has an invalid key %q", ErrInvalid, name, n, s.Key)
		case strings.HasPrefix(s.Key, redoPrefix):
			return nil, fmt.Errorf("%w: %s step %d: a key can't start with %q", ErrInvalid, name, n, redoPrefix)
		case seen[s.Key] > 0:
			return nil, fmt.Errorf("%w: %s steps %d and %d have the same key %q", ErrInvalid, name, seen[s.Key], n, s.Key)
		case s.Label == "":
			return nil, fmt.Errorf("%w: %s step %d needs a name", ErrInvalid, name, n)
		case len([]rune(s.Label)) > maxLabelLen:
			return nil, fmt.Errorf("%w: %s step %d: the name can be at most %d characters", ErrInvalid, name, n, maxLabelLen)
		case len([]rune(s.Who)) > maxWhoLen:
			return nil, fmt.Errorf("%w: %s step %d: who does it can be at most %d characters", ErrInvalid, name, n, maxWhoLen)
		case len([]rune(s.Hint)) > maxHintLen:
			return nil, fmt.Errorf("%w: %s step %d: the description can be at most %d characters", ErrInvalid, name, n, maxHintLen)
		case s.Kind != StepWork && s.Kind != StepReview && s.Kind != StepAction:
			return nil, fmt.Errorf("%w: %s step %d has an unknown kind %q", ErrInvalid, name, n, s.Kind)
		case s.Phase.order() < 0:
			return nil, fmt.Errorf("%w: %s step %d has an unknown phase %q", ErrInvalid, name, n, s.Phase)
		}
		if s.Who == "" {
			s.Who = you
		}
		seen[s.Key] = n

		if s.Kind != StepReview {
			s.ChangesTo, s.ChangesNewRound, s.ChangesRestart, s.ApproveLabel = "", false, false, ""
		} else {
			if len([]rune(s.ApproveLabel)) > maxApproveLen {
				return nil, fmt.Errorf("%w: %s step %d: the approve button can be at most %d characters", ErrInvalid, name, n, maxApproveLen)
			}
			if s.ApproveLabel == defaultApprove {
				s.ApproveLabel = ""
			}
			results := 0
			for _, on := range []bool{s.ChangesTo != "", s.ChangesNewRound, s.ChangesRestart} {
				if on {
					results++
				}
			}
			switch {
			case results > 1:
				return nil, fmt.Errorf("%w: %s step %d: pick one thing for “changes requested” to do", ErrInvalid, name, n)
			// Back to a step this round already went through
			case s.ChangesTo != "" && seen[s.ChangesTo] == 0:
				return nil, fmt.Errorf("%w: %s step %d: “changes requested” can only go back to an earlier step", ErrInvalid, name, n)
			case s.ChangesTo == s.Key && s.ChangesTo != "":
				return nil, fmt.Errorf("%w: %s step %d: “changes requested” can’t go back to the review itself", ErrInvalid, name, n)
			case s.ChangesNewRound && !hasAgain:
				return nil, fmt.Errorf("%w: %s step %d starts a review-back, so add the review-back steps first", ErrInvalid, name, n)
			}
		}
		tidy = append(tidy, s)
	}
	return tidy, nil
}

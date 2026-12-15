package worklog

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// PhaseSetting is one of the table's phase columns as an admin set it up
// (Maintenance): its names, what it's for and its colour. Its place in the
// list is its place in the table and in a BlackBox ticket's workflow.
type PhaseSetting struct {
	Phase      Phase
	Label      string // the full name, the progress sheets' column header
	ShortLabel string // where space is tight, e.g. the table's header
	Hint       string
	Color      string // "#rrggbb"
	// The ticket types (and BlackBoxKey) that don't use it: their rows have
	// no time in its column. None: every type uses it, ones added later too.
	HiddenFor []string
}

// BlackBoxKey stands for BlackBox tickets, which have no type, wherever the
// ticket types are listed: their phases, their steps.
const BlackBoxKey = "blackbox"

// IsUsedBy reports whether tickets of the type (or BlackBoxKey) use it.
func (s PhaseSetting) IsUsedBy(key string) bool {
	return !slices.Contains(s.HiddenFor, key)
}

// PhasesFor lists the phases tickets of the type (or BlackBoxKey) use, in
// order.
func PhasesFor(key string) []Phase {
	var phases []Phase
	for _, s := range PhaseSettings() {
		if s.IsUsedBy(key) {
			phases = append(phases, s.Phase)
		}
	}
	return phases
}

// typeKeys are every ticket type's key, and BlackBoxKey.
func typeKeys() []string {
	keys := []string{BlackBoxKey}
	for _, t := range Types() {
		keys = append(keys, string(t))
	}
	return keys
}

// PhaseRepository keeps the phases as an admin set them up.
type PhaseRepository interface {
	// FindAll returns the phases in order; none when nobody changed them.
	FindAll(ctx context.Context) ([]PhaseSetting, error)
	// SaveAll replaces them; none puts back the built-in ones.
	SaveAll(ctx context.Context, phases []PhaseSetting, at time.Time) error
	// IsUsed reports whether any time, timer or ticket's step is on p.
	IsUsed(ctx context.Context, p Phase) (bool, error)
}

// defaultPhaseColors match the app's palette (frontend lib/colors.ts).
var defaultPhaseColors = map[Phase]string{
	PhaseInvestigation: "#8f7cf8",
	PhaseConfirmation:  "#ef4f8b",
	PhasePlanning:      "#f6a75c",
	PhaseCoding:        "#5b9dff",
	PhaseTesting:       "#3ccf91",
	PhaseReview:        "#a0a6c0",
}

// DefaultPhaseSettings are the built-in phases as the app comes with them.
func DefaultPhaseSettings() []PhaseSetting {
	phases := builtInPhases()
	settings := make([]PhaseSetting, len(phases))
	for i, p := range phases {
		settings[i] = PhaseSetting{
			Phase: p, Label: phaseLabels[p], ShortLabel: shortPhaseLabels[p], Hint: phaseHints[p],
			Color: defaultPhaseColors[p],
		}
	}
	return settings
}

// phasesInUse are the phases every request sees; nil for the built-in ones.
var phasesInUse = struct {
	sync.RWMutex
	list []PhaseSetting
}{}

// UsePhases puts phases in use, replacing the ones before; none puts back
// the built-in ones.
func UsePhases(phases []PhaseSetting) {
	phasesInUse.Lock()
	defer phasesInUse.Unlock()
	if len(phases) == 0 {
		phasesInUse.list = nil
		return
	}
	phasesInUse.list = clonePhaseSettings(phases)
}

func clonePhaseSettings(phases []PhaseSetting) []PhaseSetting {
	out := make([]PhaseSetting, len(phases))
	for i, s := range phases {
		s.HiddenFor = slices.Clone(s.HiddenFor)
		out[i] = s
	}
	return out
}

// PhaseSettings are the phases in use, in order.
func PhaseSettings() []PhaseSetting {
	phasesInUse.RLock()
	defer phasesInUse.RUnlock()
	if phasesInUse.list == nil {
		return DefaultPhaseSettings()
	}
	return clonePhaseSettings(phasesInUse.list)
}

// PhasesCustomized reports whether an admin changed the phases.
func PhasesCustomized() bool {
	phasesInUse.RLock()
	defer phasesInUse.RUnlock()
	return phasesInUse.list != nil
}

// settingOf is p's setting; a phase not in use (none should be) has its key
// as its names.
func settingOf(p Phase) PhaseSetting {
	for _, s := range PhaseSettings() {
		if s.Phase == p {
			return s
		}
	}
	return PhaseSetting{Phase: p, Label: string(p), ShortLabel: string(p), Color: "#a0a6c0"}
}

const (
	maxPhases          = 16
	maxPhaseLabelLen   = 60
	maxPhaseShortLen   = 16
	maxPhaseHintLen    = 300
	maxPhaseKeyLen     = 40
	defaultAddedColour = "#3db9c1"
)

var (
	phaseKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	colorPattern    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// ValidatePhases checks the phases an admin set up and returns them tidied:
// every built-in phase is still there (they can be renamed and moved, not
// removed), keys are unique, and each has a name. A blank short name is the
// name, a blank colour a default.
func ValidatePhases(phases []PhaseSetting) ([]PhaseSetting, error) {
	if len(phases) > maxPhases {
		return nil, fmt.Errorf("%w: there can be at most %d phases", ErrInvalid, maxPhases)
	}
	tidy := make([]PhaseSetting, 0, len(phases))
	seen := map[Phase]bool{}
	labels := map[string]int{}
	for i, s := range phases {
		n := i + 1
		s.Phase = Phase(strings.TrimSpace(string(s.Phase)))
		s.Label = strings.TrimSpace(s.Label)
		s.ShortLabel = strings.TrimSpace(s.ShortLabel)
		s.Hint = strings.TrimSpace(s.Hint)
		s.Color = strings.ToLower(strings.TrimSpace(s.Color))
		if s.ShortLabel == "" {
			s.ShortLabel = s.Label
		}
		if s.Color == "" {
			s.Color = defaultAddedColour
			if c, ok := defaultPhaseColors[s.Phase]; ok {
				s.Color = c
			}
		}
		switch {
		case len(s.Phase) == 0 || len(s.Phase) > maxPhaseKeyLen || !phaseKeyPattern.MatchString(string(s.Phase)):
			return nil, fmt.Errorf("%w: phase %d has an invalid key %q", ErrInvalid, n, s.Phase)
		case seen[s.Phase]:
			return nil, fmt.Errorf("%w: phase %d has the same key as another, %q", ErrInvalid, n, s.Phase)
		case s.Label == "":
			return nil, fmt.Errorf("%w: phase %d needs a name", ErrInvalid, n)
		case labels[strings.ToLower(s.Label)] > 0:
			return nil, fmt.Errorf("%w: phases %d and %d are both named %q", ErrInvalid, labels[strings.ToLower(s.Label)], n, s.Label)
		case len([]rune(s.Label)) > maxPhaseLabelLen:
			return nil, fmt.Errorf("%w: phase %d: the name can be at most %d characters", ErrInvalid, n, maxPhaseLabelLen)
		case len([]rune(s.ShortLabel)) > maxPhaseShortLen:
			return nil, fmt.Errorf("%w: phase %d: the short name can be at most %d characters", ErrInvalid, n, maxPhaseShortLen)
		case len([]rune(s.Hint)) > maxPhaseHintLen:
			return nil, fmt.Errorf("%w: phase %d: the description can be at most %d characters", ErrInvalid, n, maxPhaseHintLen)
		case !colorPattern.MatchString(s.Color):
			return nil, fmt.Errorf("%w: phase %d: the colour must look like #5b9dff", ErrInvalid, n)
		}
		// Who doesn't use it: known types only, each once, in their order
		keys := typeKeys()
		hidden := []string{}
		for _, k := range keys {
			if slices.Contains(s.HiddenFor, k) {
				hidden = append(hidden, k)
			}
		}
		switch {
		case len(hidden) == len(keys):
			return nil, fmt.Errorf("%w: %q isn't used by any ticket type; remove it instead", ErrInvalid, s.Label)
		// BlackBox's confirmations and reviews move its tickets by them
		case s.Phase.IsBuiltIn() && slices.Contains(hidden, BlackBoxKey):
			return nil, fmt.Errorf("%w: BlackBox tickets need %q, a built-in phase", ErrInvalid, s.Label)
		}
		s.HiddenFor = hidden
		if len(hidden) == 0 {
			s.HiddenFor = nil
		}
		seen[s.Phase] = true
		labels[strings.ToLower(s.Label)] = n
		tidy = append(tidy, s)
	}
	for _, p := range builtInPhases() {
		if !seen[p] {
			return nil, fmt.Errorf("%w: %q is built in and can't be removed, only renamed", ErrInvalid, phaseLabels[p])
		}
	}
	return tidy, nil
}

// CheckStepPhases fails if a step of the type's workflow puts its time in a
// phase the type doesn't use, under phases. An action takes no time, so its
// phase doesn't matter.
func CheckStepPhases(t TicketType, w Workflow, phases []PhaseSetting) error {
	used := map[Phase]bool{}
	for _, s := range phases {
		used[s.Phase] = s.IsUsedBy(string(t))
	}
	for _, steps := range [][]FlowStep{w.First, w.Again} {
		for _, step := range steps {
			if step.Kind != StepAction && !used[step.Phase] {
				return fmt.Errorf("%w: the %s step “%s” puts its time in %q, which %s tickets don't use",
					ErrInvalid, t.Label(), step.Label, step.Phase.Label(), t.Label())
			}
		}
	}
	return nil
}

// PhasesForNewType are phases with a new type's use of each: like the type
// it copies, or (copying none) every phase except those only some types use,
// though always the ones its steps put time in.
func PhasesForNewType(phases []PhaseSetting, t TicketType, copyFrom TicketType, w Workflow) []PhaseSetting {
	stepPhases := map[Phase]bool{}
	for _, s := range append(append([]FlowStep{}, w.First...), w.Again...) {
		if s.Kind != StepAction {
			stepPhases[s.Phase] = true
		}
	}
	out := clonePhaseSettings(phases)
	for i, s := range out {
		hide := false
		if copyFrom != "" {
			hide = !s.IsUsedBy(string(copyFrom))
		} else {
			for _, other := range Types() {
				if other != t && !s.IsUsedBy(string(other)) {
					hide = true
				}
			}
		}
		if hide && !stepPhases[s.Phase] {
			out[i].HiddenFor = append(out[i].HiddenFor, string(t))
		}
	}
	return out
}

// PhasesWithUse are phases with the type (or BlackBoxKey) using exactly
// the ones in used, in whatever order they're given.
func PhasesWithUse(phases []PhaseSetting, key string, used []Phase) []PhaseSetting {
	out := clonePhaseSettings(phases)
	for i, s := range out {
		hidden := slices.DeleteFunc(s.HiddenFor, func(k string) bool { return k == key })
		if !slices.Contains(used, s.Phase) {
			hidden = append(hidden, key)
		}
		out[i].HiddenFor = hidden
	}
	return out
}

// SamePhaseUse reports whether two phase lists have the same phases used by
// the same types.
func SamePhaseUse(a, b []PhaseSetting) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := slices.Clone(a[i].HiddenFor), slices.Clone(b[i].HiddenFor)
		slices.Sort(x)
		slices.Sort(y)
		if a[i].Phase != b[i].Phase || !slices.Equal(x, y) {
			return false
		}
	}
	return true
}

// PhasesWithoutType are phases with a deleted type taken out of who doesn't
// use them.
func PhasesWithoutType(phases []PhaseSetting, t TicketType) []PhaseSetting {
	out := clonePhaseSettings(phases)
	for i := range out {
		out[i].HiddenFor = slices.DeleteFunc(out[i].HiddenFor, func(k string) bool { return k == string(t) })
	}
	return out
}

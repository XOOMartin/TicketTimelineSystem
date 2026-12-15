package worklog

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"crud_app/internal/domain/project"
)

// TypeSetting is a ticket type as an admin set it up (Maintenance): its name
// and the repos whose tickets can have it. Admins can add types; the
// built-in four can be renamed, but keep their repos (a repo's first type is
// the one its tickets have when none was picked) and can't be removed.
type TypeSetting struct {
	Type    TicketType
	Label   string
	Repos   []project.Repo
	BuiltIn bool
}

// TypeSettingRepository keeps the ticket types as admins set them up.
type TypeSettingRepository interface {
	// FindAll returns every type in order; none when nobody changed them.
	FindAll(ctx context.Context) ([]TypeSetting, error)
	SaveAll(ctx context.Context, types []TypeSetting, at time.Time) error
	// IsUsed reports whether any ticket of the repo (any repo for "") has
	// the type.
	IsUsed(ctx context.Context, t TicketType, repo project.Repo) (bool, error)
}

// DefaultTypeSettings are the four built-in types.
func DefaultTypeSettings() []TypeSetting {
	var settings []TypeSetting
	for _, t := range builtInTypes() {
		s := TypeSetting{Type: t, Label: typeLabels[t], BuiltIn: true}
		for _, p := range project.All() {
			for _, r := range p.Repos() {
				if slices.Contains(builtInTypesFor(r), t) {
					s.Repos = append(s.Repos, r)
				}
			}
		}
		settings = append(settings, s)
	}
	return settings
}

// typesInUse are the types every request sees; nil for the built-in four.
var typesInUse = struct {
	sync.RWMutex
	list []TypeSetting
}{}

// UseTypes puts types in use, replacing the ones before; none puts back the
// built-in four.
func UseTypes(types []TypeSetting) {
	typesInUse.Lock()
	defer typesInUse.Unlock()
	if len(types) == 0 {
		typesInUse.list = nil
		return
	}
	typesInUse.list = cloneTypeSettings(types)
}

// TypeSettings are the types in use, built-in ones first.
func TypeSettings() []TypeSetting {
	typesInUse.RLock()
	defer typesInUse.RUnlock()
	if typesInUse.list == nil {
		return DefaultTypeSettings()
	}
	return cloneTypeSettings(typesInUse.list)
}

func cloneTypeSettings(types []TypeSetting) []TypeSetting {
	out := make([]TypeSetting, len(types))
	for i, s := range types {
		s.Repos = slices.Clone(s.Repos)
		out[i] = s
	}
	return out
}

// IsType reports whether t is one of the ticket types in use.
func IsType(t TicketType) bool {
	return slices.Contains(Types(), t)
}

// IsBuiltInType reports whether t is one the app came with.
func IsBuiltInType(t TicketType) bool {
	return slices.Contains(builtInTypes(), t)
}

// typedRepos are the repos whose tickets have types: SPinno's.
func typedRepos() []project.Repo {
	var repos []project.Repo
	for _, p := range project.All() {
		repos = append(repos, p.Repos()...)
	}
	return repos
}

const (
	maxTypes        = 20
	maxTypeLabelLen = 40
	maxTypeKeyLen   = 40
)

var typeKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// reservedTypeKeys can't be a type's key: BlackBox's steps sit under it
// among the workflows the forms get.
var reservedTypeKeys = []string{"blackbox"}

// ValidateTypes checks the types an admin set up and returns them tidied.
// The built-in ones are all there, first, in their order and with their
// repos; added ones have a key, a name, and at least one SPinno repo.
func ValidateTypes(types []TypeSetting) ([]TypeSetting, error) {
	if len(types) > maxTypes {
		return nil, fmt.Errorf("%w: there can be at most %d ticket types", ErrInvalid, maxTypes)
	}
	builtIn := DefaultTypeSettings()
	if len(types) < len(builtIn) {
		return nil, fmt.Errorf("%w: the built-in ticket types can't be removed", ErrInvalid)
	}
	tidy := make([]TypeSetting, 0, len(types))
	seen := map[TicketType]bool{}
	labels := map[string]bool{}
	for i, s := range types {
		s.Type = TicketType(strings.TrimSpace(string(s.Type)))
		s.Label = strings.TrimSpace(s.Label)
		if i < len(builtIn) {
			if s.Type != builtIn[i].Type {
				return nil, fmt.Errorf("%w: the built-in ticket types come first, in their order", ErrInvalid)
			}
			// Their repos stay: a repo's first type is its tickets' default
			s.Repos, s.BuiltIn = builtIn[i].Repos, true
		} else {
			s.BuiltIn = false
			if IsBuiltInType(s.Type) {
				return nil, fmt.Errorf("%w: %q is a built-in ticket type", ErrInvalid, s.Type)
			}
			repos := []project.Repo{}
			for _, r := range typedRepos() {
				if slices.Contains(s.Repos, r) {
					repos = append(repos, r)
				}
			}
			if len(repos) == 0 || len(repos) != len(s.Repos) {
				return nil, fmt.Errorf("%w: %q needs one or more SPinno repos, and only those", ErrInvalid, s.Label)
			}
			s.Repos = repos
		}
		switch {
		case !typeKeyPattern.MatchString(string(s.Type)) || len(s.Type) > maxTypeKeyLen ||
			slices.Contains(reservedTypeKeys, string(s.Type)):
			return nil, fmt.Errorf("%w: invalid ticket type key %q", ErrInvalid, s.Type)
		case seen[s.Type]:
			return nil, fmt.Errorf("%w: two ticket types have the key %q", ErrInvalid, s.Type)
		case s.Label == "":
			return nil, fmt.Errorf("%w: every ticket type needs a name", ErrInvalid)
		case len([]rune(s.Label)) > maxTypeLabelLen:
			return nil, fmt.Errorf("%w: a ticket type's name can be at most %d characters", ErrInvalid, maxTypeLabelLen)
		case labels[strings.ToLower(s.Label)]:
			return nil, fmt.Errorf("%w: two ticket types are named %q", ErrInvalid, s.Label)
		}
		seen[s.Type] = true
		labels[strings.ToLower(s.Label)] = true
		tidy = append(tidy, s)
	}
	return tidy, nil
}

// NewTypeKey is a key for a type named label, e.g. "Bug fix" → bug_fix, not
// taken by a type in use.
func NewTypeKey(label string) TicketType {
	var b strings.Builder
	underscore := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
			underscore = false
		case b.Len() > 0 && !underscore:
			b.WriteByte('_')
			underscore = true
		}
	}
	base := strings.TrimRight(b.String(), "_")
	if len(base) > 30 {
		base = strings.TrimRight(base[:30], "_")
	}
	if base == "" || slices.Contains(reservedTypeKeys, base) {
		base = "type"
	}
	key := TicketType(base)
	for n := 2; IsType(key) || IsBuiltInType(key); n++ {
		key = TicketType(fmt.Sprintf("%s_%d", base, n))
	}
	return key
}

// StarterWorkflow is a new type's steps when it doesn't copy another's:
// the work, then a review that can send it back. Their time goes in the
// phases the type uses (none given: all of them): the work's in the first,
// the review's in Review if it's one, else the last.
func StarterWorkflow(used []Phase) Workflow {
	if len(used) == 0 {
		used = Phases()
	}
	review := used[len(used)-1]
	if slices.Contains(used, PhaseReview) {
		review = PhaseReview
	}
	return Workflow{First: []FlowStep{
		{Key: "work", Label: "Work", Who: you, Kind: StepWork, Phase: used[0], Hint: "Do the work."},
		{Key: "review", Label: "Review", Who: "Reviewer", Kind: StepReview, Phase: review,
			Hint: "Someone reviews the work. Approving finishes the ticket.", ChangesTo: "work"},
	}}
}

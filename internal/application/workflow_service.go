package application

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"crud_app/internal/domain/project"
	"crud_app/internal/domain/worklog"
)

// WorkflowService lets admins set up the ticket types (Maintenance): add,
// rename and delete types, and change each one's steps. It puts the changes
// in use for everyone.
type WorkflowService struct {
	workflows worklog.WorkflowRepository
	types     worklog.TypeSettingRepository
	// Which types use each phase changes with the types
	phases worklog.PhaseRepository
	// One change at a time, so what's in use matches what's saved
	mu sync.Mutex
}

func NewWorkflowService(workflows worklog.WorkflowRepository, types worklog.TypeSettingRepository, phases worklog.PhaseRepository) *WorkflowService {
	return &WorkflowService{workflows: workflows, types: types, phases: phases}
}

// savePhases saves which types use each phase, after a type was added or
// deleted, and puts it in use. The phases as they came are left alone.
func (s *WorkflowService) savePhases(ctx context.Context, phases []worklog.PhaseSetting) error {
	if !worklog.PhasesCustomized() {
		changed := false
		for _, p := range phases {
			changed = changed || len(p.HiddenFor) > 0
		}
		if !changed {
			return nil
		}
	}
	if err := s.phases.SaveAll(ctx, phases, time.Now()); err != nil {
		return err
	}
	worklog.UsePhases(phases)
	return nil
}

// TypeWorkflow is a ticket type as it is now: its name and repos, its
// steps, and whether an admin changed them from the built-in ones.
type TypeWorkflow struct {
	Type       worklog.TicketType
	Setting    worklog.TypeSetting
	Workflow   worklog.Workflow
	Customized bool
}

// TypeCommand is a ticket type's name and repos, as an admin gave them.
type TypeCommand struct {
	Label string
	Repos []string
	// A new type's steps start as a copy of this type's; "" for a starter
	// of two steps
	CopyFrom string
	// The phases a new type uses; none for the ones every type uses (or,
	// copying, the copied type's)
	Phases []string
}

func toPhases(names []string) []worklog.Phase {
	phases := make([]worklog.Phase, len(names))
	for i, n := range names {
		phases[i] = worklog.Phase(n)
	}
	return phases
}

// withUse is the phases with key using exactly used, checked.
func withUse(key string, used []worklog.Phase) ([]worklog.PhaseSetting, error) {
	return worklog.ValidatePhases(worklog.PhasesWithUse(worklog.PhaseSettings(), key, used))
}

// savePhaseUse saves the phases if who uses them changed.
func (s *WorkflowService) savePhaseUse(ctx context.Context, phases []worklog.PhaseSetting) error {
	if worklog.SamePhaseUse(phases, worklog.PhaseSettings()) {
		return nil
	}
	if err := s.phases.SaveAll(ctx, phases, time.Now()); err != nil {
		return err
	}
	worklog.UsePhases(phases)
	return nil
}

// SaveBlackBoxPhases sets which phases BlackBox tickets use; always the
// built-in six, which its reviews move tickets by.
func (s *WorkflowService) SaveBlackBoxPhases(ctx context.Context, used []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	phases, err := withUse(worklog.BlackBoxKey, toPhases(used))
	if err != nil {
		return err
	}
	return s.savePhaseUse(ctx, phases)
}

// Load puts the saved changes in use; called when the server starts.
func (s *WorkflowService) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(ctx)
}

func (s *WorkflowService) load(ctx context.Context) error {
	types, err := s.types.FindAll(ctx)
	if err != nil {
		return err
	}
	if len(types) > 0 {
		if types, err = worklog.ValidateTypes(types); err != nil {
			// Saved types the app can't use any more: the built-in ones
			// rather than none at all
			log.Printf("ticket types: %v; using the built-in ones", err)
			types = nil
		}
	}
	worklog.UseTypes(types)

	all, err := s.workflows.FindAll(ctx)
	if err != nil {
		return err
	}
	// A type that no longer exists is left out
	for t := range all {
		if !worklog.IsType(t) {
			delete(all, t)
		}
	}
	worklog.UseWorkflows(all)
	return nil
}

// All lists every type's steps, in the order the forms offer the types.
func (s *WorkflowService) All() []TypeWorkflow {
	all := make([]TypeWorkflow, 0, len(worklog.Types()))
	for _, t := range worklog.Types() {
		all = append(all, s.of(t))
	}
	return all
}

func (s *WorkflowService) of(t worklog.TicketType) TypeWorkflow {
	tw := TypeWorkflow{Type: t, Workflow: worklog.WorkflowOf(t), Customized: worklog.IsCustomized(t)}
	for _, setting := range worklog.TypeSettings() {
		if setting.Type == t {
			tw.Setting = setting
		}
	}
	return tw
}

// Save changes a type's steps. Tickets on a step that's gone carry on from
// the step their time says they're at.
// With used (nil: unchanged), the phases the type uses change with them:
// both are checked together, so a step can move into a phase the type
// starts using, out of one it stops using.
func (s *WorkflowService) Save(ctx context.Context, typeName string, w worklog.Workflow, used []string) (TypeWorkflow, error) {
	t, err := parseTicketType(typeName)
	if err != nil {
		return TypeWorkflow{}, err
	}
	w, err = worklog.ValidateWorkflow(w)
	if err != nil {
		return TypeWorkflow{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phases := worklog.PhaseSettings()
	if used != nil {
		if phases, err = withUse(string(t), toPhases(used)); err != nil {
			return TypeWorkflow{}, err
		}
	}
	if err := worklog.CheckStepPhases(t, w, phases); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.workflows.Save(ctx, t, w, time.Now()); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.savePhaseUse(ctx, phases); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.load(ctx); err != nil {
		return TypeWorkflow{}, err
	}
	return s.of(t), nil
}

// Reset puts a built-in type back to its built-in steps.
func (s *WorkflowService) Reset(ctx context.Context, typeName string) (TypeWorkflow, error) {
	t, err := parseTicketType(typeName)
	if err != nil {
		return TypeWorkflow{}, err
	}
	if !worklog.IsBuiltInType(t) {
		return TypeWorkflow{}, fmt.Errorf("%w: %s was added, so it has no built-in steps", worklog.ErrInvalid, t.Label())
	}
	if err := worklog.CheckStepPhases(t, worklog.DefaultWorkflowOf(t), worklog.PhaseSettings()); err != nil {
		return TypeWorkflow{}, fmt.Errorf("%w; turn that phase on for %s first", err, t.Label())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.workflows.Delete(ctx, t); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.load(ctx); err != nil {
		return TypeWorkflow{}, err
	}
	return s.of(t), nil
}

func parseTicketType(name string) (worklog.TicketType, error) {
	t := worklog.TicketType(name)
	if !worklog.IsType(t) {
		return "", fmt.Errorf("%w: unknown ticket type %q", worklog.ErrNotFound, name)
	}
	return t, nil
}

func toRepos(names []string) []project.Repo {
	repos := make([]project.Repo, len(names))
	for i, n := range names {
		repos[i] = project.Repo(n)
	}
	return repos
}

// saveTypes checks and saves the types, then puts them in use.
func (s *WorkflowService) saveTypes(ctx context.Context, types []worklog.TypeSetting) error {
	types, err := worklog.ValidateTypes(types)
	if err != nil {
		return err
	}
	return s.types.SaveAll(ctx, types, time.Now())
}

// CreateType adds a ticket type, its steps a copy of another type's or a
// starter of two steps.
func (s *WorkflowService) CreateType(ctx context.Context, cmd TypeCommand) (TypeWorkflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	used := toPhases(cmd.Phases)
	w := worklog.StarterWorkflow(used)
	var from worklog.TicketType
	if cmd.CopyFrom != "" {
		var err error
		if from, err = parseTicketType(cmd.CopyFrom); err != nil {
			return TypeWorkflow{}, err
		}
		copied := worklog.WorkflowOf(from)
		w = worklog.Workflow{First: copied.First, Again: copied.Again}
	}
	w, err := worklog.ValidateWorkflow(w)
	if err != nil {
		return TypeWorkflow{}, err
	}
	t := worklog.NewTypeKey(cmd.Label)
	if len(used) > 0 {
		if err := worklog.CheckStepPhases(t, w, worklog.PhasesWithUse(worklog.PhaseSettings(), string(t), used)); err != nil {
			return TypeWorkflow{}, fmt.Errorf("%w; pick that phase too, or start from a blank type", err)
		}
	}
	types := append(worklog.TypeSettings(), worklog.TypeSetting{Type: t, Label: cmd.Label, Repos: toRepos(cmd.Repos)})
	if _, err := worklog.ValidateTypes(types); err != nil {
		return TypeWorkflow{}, err
	}
	// Its steps first: steps of a type that isn't there are left out
	if err := s.workflows.Save(ctx, t, w, time.Now()); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.saveTypes(ctx, types); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.load(ctx); err != nil {
		return TypeWorkflow{}, err
	}
	// The phases it uses: those picked, else like the type it copies, or
	// the ones every type uses
	if len(used) > 0 {
		phases, err := withUse(string(t), used)
		if err != nil {
			return TypeWorkflow{}, err
		}
		if err := s.savePhaseUse(ctx, phases); err != nil {
			return TypeWorkflow{}, err
		}
	} else if err := s.savePhases(ctx, worklog.PhasesForNewType(worklog.PhaseSettings(), t, from, w)); err != nil {
		return TypeWorkflow{}, err
	}
	return s.of(t), nil
}

// UpdateType renames a type, and changes an added one's repos. A repo whose
// tickets have the type can't be taken off it.
func (s *WorkflowService) UpdateType(ctx context.Context, typeName string, cmd TypeCommand) (TypeWorkflow, error) {
	t, err := parseTicketType(typeName)
	if err != nil {
		return TypeWorkflow{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	types := worklog.TypeSettings()
	for i, setting := range types {
		if setting.Type != t {
			continue
		}
		types[i].Label = cmd.Label
		if setting.BuiltIn {
			break
		}
		next := toRepos(cmd.Repos)
		for _, repo := range setting.Repos {
			if slices.Contains(next, repo) {
				continue
			}
			used, err := s.types.IsUsed(ctx, t, repo)
			if err != nil {
				return TypeWorkflow{}, err
			}
			if used {
				return TypeWorkflow{}, fmt.Errorf("%w: %s tickets are %s, so it stays in their repo",
					worklog.ErrInvalid, repo.Label(), setting.Label)
			}
		}
		types[i].Repos = next
	}
	if err := s.saveTypes(ctx, types); err != nil {
		return TypeWorkflow{}, err
	}
	if err := s.load(ctx); err != nil {
		return TypeWorkflow{}, err
	}
	return s.of(t), nil
}

// DeleteType removes an added type, while no ticket has it.
func (s *WorkflowService) DeleteType(ctx context.Context, typeName string) error {
	t, err := parseTicketType(typeName)
	if err != nil {
		return err
	}
	if worklog.IsBuiltInType(t) {
		return fmt.Errorf("%w: %s is built in, so it can be renamed but not deleted", worklog.ErrInvalid, t.Label())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	used, err := s.types.IsUsed(ctx, t, "")
	if err != nil {
		return err
	}
	if used {
		return fmt.Errorf("%w: some tickets are %s; change their type first", worklog.ErrInvalid, t.Label())
	}
	types := slices.DeleteFunc(worklog.TypeSettings(), func(setting worklog.TypeSetting) bool { return setting.Type == t })
	if err := s.saveTypes(ctx, types); err != nil {
		return err
	}
	if err := s.workflows.Delete(ctx, t); err != nil {
		return err
	}
	if err := s.load(ctx); err != nil {
		return err
	}
	return s.savePhases(ctx, worklog.PhasesWithoutType(worklog.PhaseSettings(), t))
}

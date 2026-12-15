package application

import (
	"context"
	"fmt"
	"sync"
	"time"

	"crud_app/internal/domain/worklog"
)

// PhaseService lets admins set up the table's phase columns (Maintenance):
// rename and move them, add new ones, and remove added ones nobody used.
type PhaseService struct {
	phases worklog.PhaseRepository
	// One change at a time, so what's in use matches what's saved
	mu sync.Mutex
}

func NewPhaseService(phases worklog.PhaseRepository) *PhaseService {
	return &PhaseService{phases: phases}
}

// Load puts the saved phases in use; called when the server starts.
func (s *PhaseService) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(ctx)
}

func (s *PhaseService) load(ctx context.Context) error {
	all, err := s.phases.FindAll(ctx)
	if err != nil {
		return err
	}
	worklog.UsePhases(all)
	return nil
}

// All lists the phases in use, in order.
func (s *PhaseService) All() []worklog.PhaseSetting {
	return worklog.PhaseSettings()
}

// Save sets up the phases. An added phase can be removed only while no
// time, timer or ticket is on it, and no ticket type's step puts its time
// there.
func (s *PhaseService) Save(ctx context.Context, phases []worklog.PhaseSetting) ([]worklog.PhaseSetting, error) {
	phases, err := worklog.ValidatePhases(phases)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRemovable(ctx, phases); err != nil {
		return nil, err
	}
	for _, t := range worklog.Types() {
		if err := worklog.CheckStepPhases(t, worklog.WorkflowOf(t), phases); err != nil {
			return nil, fmt.Errorf("%w; change that step first", err)
		}
	}
	if err := s.phases.SaveAll(ctx, phases, time.Now()); err != nil {
		return nil, err
	}
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	return worklog.PhaseSettings(), nil
}

// Reset puts back the built-in six. Fails while an added phase is in use.
func (s *PhaseService) Reset(ctx context.Context) ([]worklog.PhaseSetting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRemovable(ctx, worklog.DefaultPhaseSettings()); err != nil {
		return nil, err
	}
	if err := s.phases.SaveAll(ctx, nil, time.Now()); err != nil {
		return nil, err
	}
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	return worklog.PhaseSettings(), nil
}

// checkRemovable fails if a phase in use now, missing from next, has
// anything on it.
func (s *PhaseService) checkRemovable(ctx context.Context, next []worklog.PhaseSetting) error {
	kept := map[worklog.Phase]bool{}
	for _, p := range next {
		kept[p.Phase] = true
	}
	for _, p := range worklog.PhaseSettings() {
		if kept[p.Phase] {
			continue
		}
		used, err := s.phases.IsUsed(ctx, p.Phase)
		if err != nil {
			return err
		}
		if used {
			return fmt.Errorf("%w: %q has time logged on it, so it can't be removed", worklog.ErrInvalid, p.Label)
		}
		for _, t := range worklog.Types() {
			w := worklog.WorkflowOf(t)
			for _, step := range append(append([]worklog.FlowStep{}, w.First...), w.Again...) {
				if step.Phase == p.Phase {
					return fmt.Errorf("%w: %q is used by the %s step “%s”; change that step first",
						worklog.ErrInvalid, p.Label, t.Label(), step.Label)
				}
			}
		}
	}
	return nil
}

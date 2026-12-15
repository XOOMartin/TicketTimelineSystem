package worklog

import (
	"context"
	"fmt"

	"crud_app/internal/domain/project"
	"crud_app/internal/domain/user"
)

// ParentOf is the ticket a SPinno ticket is to sit under: a spec, backend or
// web ticket (repo, "" for spec, as before any other could be a parent) of
// the same project, by its number. A ticket can't sit under itself.
func ParentOf(child TicketKey, repo, number string) (TicketKey, error) {
	if !child.Repo.HasParent() {
		return TicketKey{}, fmt.Errorf("%w: only SPinno tickets sit under a parent ticket", ErrInvalid)
	}
	parentRepo := project.RepoSpec
	if repo != "" {
		parentRepo = project.Repo(repo)
	}
	if !parentRepo.HasParent() {
		return TicketKey{}, fmt.Errorf("%w: a parent ticket is a spec, backend or web ticket", ErrInvalid)
	}
	n, err := ParseTicketNumber(number)
	if err != nil {
		return TicketKey{}, fmt.Errorf("%w: the parent ticket must be a number like 120", ErrInvalid)
	}
	parent := TicketKey{Project: child.Project, Repo: parentRepo, Number: n}
	if parent == child {
		return TicketKey{}, fmt.Errorf("%w: a ticket can't sit under itself", ErrInvalid)
	}
	return parent, nil
}

// Ancestors are the parent tickets above a ticket, nearest first, following
// parents; a loop (which shouldn't be stored) ends the walk.
func Ancestors(ticket TicketKey, parents map[TicketKey]TicketKey) []TicketKey {
	var up []TicketKey
	seen := map[TicketKey]bool{ticket: true}
	for p, ok := parents[ticket]; ok && !seen[p]; p, ok = parents[p] {
		up = append(up, p)
		seen[p] = true
	}
	return up
}

// ParentRepository keeps, per user, the parent ticket each SPinno ticket
// sits under.
type ParentRepository interface {
	// FindByUser returns each of the user's tickets that has a parent, by
	// ticket.
	FindByUser(ctx context.Context, userID user.ID) (map[TicketKey]TicketKey, error)
	// Set puts the ticket under parent, or under nothing when parent is nil.
	Set(ctx context.Context, userID user.ID, child TicketKey, parent *TicketKey) error
}

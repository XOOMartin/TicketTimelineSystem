package application

import (
	"testing"
	"time"

	"crud_app/internal/domain/calendar"
	"crud_app/internal/domain/project"
	"crud_app/internal/domain/report"
	"crud_app/internal/domain/user"
	"crud_app/internal/domain/worklog"
)

func TestWithFamilies(t *testing.T) {
	u, err := user.New("mark", "Mark", "mark@example.com", "hash", project.SPinno, user.RoleMember, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	key := func(repo project.Repo, n string) worklog.TicketKey {
		return worklog.TicketKey{Project: project.SPinno, Repo: repo, Number: n}
	}
	n := 0
	logged := func(k worklog.TicketKey, day string, hours float64) *worklog.CheckIn {
		d, _ := calendar.ParseDay(day)
		n++
		c, err := worklog.New(worklog.ID(string(rune('a'+n))), u.ID(), worklog.SourceApp, worklog.Entry{
			Ticket: k, Title: "Ticket " + k.Number, Phase: worklog.PhaseCoding,
			Status: worklog.StatusOngoing, Hours: hours, WorkedAt: d.Start().Add(9 * time.Hour),
		}, d.Start())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	spec, review, earlier, now, alone := key(project.RepoSpec, "189"), key(project.RepoSpec, "302"),
		key(project.RepoWeb, "3732"), key(project.RepoWeb, "3872"), key(project.RepoWeb, "999")
	history := []*worklog.CheckIn{
		logged(review, "2026-11-19", 2),
		logged(earlier, "2026-11-20", 4),
		logged(alone, "2026-11-20", 1),
		logged(now, "2026-11-25", 1.5),
	}
	parents := map[worklog.TicketKey]worklog.TicketKey{review: spec, earlier: spec, now: spec}
	week := calendar.WeekOf(mustDay(t, "2026-11-25"))
	// This week: the spec (added without time) and the one ticket worked
	rows := []report.TicketRow{{Ticket: spec}, {Ticket: now, PeriodHours: 1.5, TotalHours: 1.5}}

	got := withFamilies(week, history, []*user.User{u}, parents, rows)
	byKey := map[worklog.TicketKey]report.TicketRow{}
	for _, r := range got {
		byKey[r.Ticket] = r
	}
	if len(got) != 4 {
		t.Fatalf("want the spec and its 3 tickets, got %d rows: %+v", len(got), got)
	}
	for k, total := range map[worklog.TicketKey]float64{review: 2, earlier: 4} {
		r, ok := byKey[k]
		if !ok {
			t.Errorf("%s from an earlier week is missing", k)
			continue
		}
		if r.PeriodHours != 0 || r.TotalHours != total || r.Title != "Ticket "+k.Number {
			t.Errorf("%s: got %v this week, %v in all, title %q", k, r.PeriodHours, r.TotalHours, r.Title)
		}
	}
	if _, ok := byKey[alone]; ok {
		t.Errorf("a ticket under no parent shown from another week")
	}

	// A week before any of it was worked adds nothing (history stops there)
	if got := withFamilies(week, nil, []*user.User{u}, parents, rows[:1]); len(got) != 1 {
		t.Errorf("no history: got %d rows", len(got))
	}
}

func mustDay(t *testing.T, s string) calendar.Day {
	t.Helper()
	d, err := calendar.ParseDay(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

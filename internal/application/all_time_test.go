package application

import (
	"context"
	"testing"
	"time"

	"crud_app/internal/domain/calendar"
	"crud_app/internal/domain/project"
	"crud_app/internal/domain/user"
	"crud_app/internal/domain/worklog"
)

// Only FindByUserUntil is used: these check-ins, all of them up to the day
type checkInsUntil struct {
	worklog.Repository
	checkIns []*worklog.CheckIn
}

func (r checkInsUntil) FindByUserUntil(_ context.Context, _ user.ID, last calendar.Day) ([]*worklog.CheckIn, error) {
	var found []*worklog.CheckIn
	for _, c := range r.checkIns {
		if !last.Before(c.Day()) {
			found = append(found, c)
		}
	}
	return found, nil
}

// Only FindByUser is used: these tickets added without time
type plannedByUser struct {
	worklog.PlannedTicketRepository
	tickets map[worklog.TicketKey]worklog.PlannedTicket
}

func (r plannedByUser) FindByUser(context.Context, user.ID) (map[worklog.TicketKey]worklog.PlannedTicket, error) {
	return r.tickets, nil
}

// A ticket added without time shows from the week it was added until its end
// date, and in the week it was added even when it ended before that (a
// finished ticket put in afterwards), so it's never in no week at all.
func TestWithPlannedEndedBeforeAdded(t *testing.T) {
	u, err := user.New("gerald", "Gerald", "gerald@example.com", "hash", project.SPinno, user.RoleMember, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) calendar.Day {
		d, err := calendar.ParseDay(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	key := worklog.TicketKey{Project: project.SPinno, Repo: project.RepoSpec, Number: "183"}
	// Added on Thursday 20 November, done from 27 October to 11 November
	p, err := worklog.NewPlannedTicket(u.ID(), key, "Directory CSV", worklog.StatusDone, "", day("2026-11-20").Start())
	if err != nil {
		t.Fatal(err)
	}
	start, end := day("2026-10-27"), day("2026-11-11")
	d, err := worklog.NewTicketDates(u.ID(), key, &start, &end)
	if err != nil {
		t.Fatal(err)
	}
	planned := map[worklog.TicketKey]worklog.PlannedTicket{key: p}
	dates := map[worklog.TicketKey]worklog.TicketDates{key: d}
	for monday, want := range map[string]bool{
		"2026-11-09": false, // before it was added
		"2026-11-16": true,  // the week it was added
		"2026-11-23": false, // after its end date and the week it was added
	} {
		rows := withPlanned(u, calendar.WeekOf(day(monday)), nil, dates, planned, nil)
		if got := len(rows) == 1; got != want {
			t.Errorf("week of %s: shown = %v, want %v", monday, got, want)
		}
	}
	// All of it, from the week it was added on
	all, err := calendar.NewPeriod(day("2026-11-16"), day("2026-11-29"))
	if err != nil {
		t.Fatal(err)
	}
	if rows := withPlanned(u, all, nil, dates, planned, nil); len(rows) != 1 {
		t.Errorf("all weeks: %d rows, want 1", len(rows))
	}
}

// All time runs from the week of the user's first check-in or added ticket,
// whichever is earlier, to the end of this week.
func TestAllTimeOf(t *testing.T) {
	ctx := context.Background()
	u, err := user.New("mark", "Mark", "mark@example.com", "hash", project.BlackBox, user.RoleMember, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) calendar.Day {
		d, err := calendar.ParseDay(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	key := func(n string) worklog.TicketKey { return worklog.TicketKey{Project: project.BlackBox, Number: n} }
	logged := func(n, on string) *worklog.CheckIn {
		d := day(on)
		c, err := worklog.New(worklog.ID(n), u.ID(), worklog.SourceApp, worklog.Entry{
			Ticket: key(n), Title: "Ticket " + n, Phase: worklog.PhaseCoding,
			Status: worklog.StatusOngoing, Hours: 1, WorkedAt: d.Start().Add(9 * time.Hour),
		}, d.Start())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	added := func(n, on string) worklog.PlannedTicket {
		p, err := worklog.NewPlannedTicket(u.ID(), key(n), "Ticket "+n, worklog.StatusNotStarted, "", day(on).Start())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	today := day("2026-11-27") // a Friday

	for _, tc := range []struct {
		name        string
		checkIns    []*worklog.CheckIn
		planned     map[worklog.TicketKey]worklog.PlannedTicket
		first, last string
	}{
		{"nothing yet: this week", nil, nil, "2026-11-23", "2026-11-29"},
		{"from the first check-in's week", []*worklog.CheckIn{logged("1", "2026-11-10"), logged("2", "2026-09-03")}, nil, "2026-08-31", "2026-11-29"},
		{"an added ticket older than any check-in", []*worklog.CheckIn{logged("1", "2026-11-10")}, map[worklog.TicketKey]worklog.PlannedTicket{key("3"): added("3", "2026-10-07")}, "2026-10-05", "2026-11-29"},
	} {
		got, err := allTimeOf(ctx, checkInsUntil{checkIns: tc.checkIns}, plannedByUser{tickets: tc.planned}, u, today)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got.First() != day(tc.first) || got.Last() != day(tc.last) {
			t.Errorf("%s: got %s – %s, want %s – %s", tc.name, got.First(), got.Last(), tc.first, tc.last)
		}
	}
}

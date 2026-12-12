package tasks_test

import (
	"slices"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/tasks"
	"github.com/risadams/inkling/internal/taskstest"
)

var now = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

func lists() *taskstest.Tasks {
	return taskstest.New(now,
		taskstest.List{ID: "L1", Title: "My Tasks", Tasks: []taskstest.Task{
			{ID: "t1", Title: "Pay the gas bill", Status: "needsAction", Due: "2026-12-14T00:00:00.000Z", Position: "1"},
			{ID: "t2", Title: "Reply about the lease", Status: "completed", Completed: "2026-12-11T10:00:00.000Z", Position: "2",
				Links: []taskstest.Link{{Type: "email", Link: "https://mail.google.com/mail/#all/abc"}}},
			{ID: "t3", Title: "Gone", Status: "needsAction", Deleted: true, Position: "3"},
			{ID: "t4", Title: "A step", Status: "needsAction", Parent: "t1", Position: "1"},
		}},
		taskstest.List{ID: "L2", Title: "Shopping"},
	)
}

func TestReadingListsAndTasks(t *testing.T) {
	p := tasks.New(lists())
	got, err := p.Lists(t.Context())
	if err != nil || !slices.Equal(got, []tasks.List{{ID: "L1", Title: "My Tasks"}, {ID: "L2", Title: "Shopping"}}) {
		t.Fatalf("lists %+v, %v", got, err)
	}
	found, err := p.Tasks(t.Context(), "L1")
	if err != nil {
		t.Fatal(err)
	}
	want := []tasks.Task{
		{ID: "t1", Title: "Pay the gas bill", Due: "2026-12-14", Position: "1"},
		{ID: "t2", Title: "Reply about the lease", Done: true, DoneAt: "2026-12-11T10:00:00.000Z", Position: "2", Link: "https://mail.google.com/mail/#all/abc"},
		{ID: "t4", Title: "A step", Parent: "t1", Position: "1"},
	}
	if !slices.Equal(found, want) {
		t.Errorf("tasks\n%+v\nwant\n%+v", found, want)
	}
}

func TestReadingEveryPage(t *testing.T) {
	g := lists()
	g.PageSize = 1
	p := tasks.New(g)
	if l, err := p.Lists(t.Context()); err != nil || len(l) != 2 {
		t.Errorf("lists %+v, %v", l, err)
	}
	if found, err := p.Tasks(t.Context(), "L1"); err != nil || len(found) != 3 {
		t.Errorf("tasks %+v, %v", found, err)
	}
}

func TestMakingTickingAndDeleting(t *testing.T) {
	g := lists()
	p := tasks.New(g)
	made, err := p.Add(t.Context(), tasks.Default, tasks.Draft{Title: "  Call the plumber ", Notes: "About the boiler", Due: "2026-12-15"})
	if err != nil || made.Title != "Call the plumber" || made.Due != "2026-12-15" || made.Notes != "About the boiler" || made.ID == "" {
		t.Fatalf("made %+v, %v", made, err)
	}
	if got := g.List("L1").Tasks[0]; got.Due != "2026-12-15T00:00:00Z" {
		t.Errorf("Google was given the due day as %q", got.Due)
	}
	done, err := p.SetDone(t.Context(), "L1", made.ID, true)
	if err != nil || !done.Done || done.DoneAt == "" {
		t.Errorf("ticked off: %+v, %v", done, err)
	}
	undone, err := p.SetDone(t.Context(), "L1", made.ID, false)
	if err != nil || undone.Done || undone.DoneAt != "" {
		t.Errorf("ticked back on: %+v, %v", undone, err)
	}
	if err := p.Delete(t.Context(), "L1", made.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(t.Context(), "L1", made.ID); err != nil {
		t.Errorf("deleting it again: %v", err)
	}
	if n := len(g.List("L1").Tasks); n != 4 {
		t.Errorf("%d tasks left, want the 4 there were", n)
	}
}

func TestATaskNeedsATitleAndADay(t *testing.T) {
	p := tasks.New(lists())
	if _, err := p.Add(t.Context(), "L1", tasks.Draft{Title: "  "}); err == nil {
		t.Error("made a task with no title")
	}
	if _, err := p.Add(t.Context(), "L1", tasks.Draft{Title: "x", Due: "Friday"}); err == nil {
		t.Error("made a task due on no date")
	}
	if _, err := p.SetDone(t.Context(), "nowhere", "t1", true); !tasks.NotFound(err) {
		t.Errorf("a list that isn't there: %v", err)
	}
}

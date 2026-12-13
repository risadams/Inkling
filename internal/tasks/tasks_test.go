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

func TestChangingATask(t *testing.T) {
	g := lists()
	p := tasks.New(g)
	changed, err := p.Update(t.Context(), "L1", "t1", tasks.Change{Title: " Pay the gas bill today ", Notes: "Account 12", Due: "2026-12-13"})
	if err != nil || changed.Title != "Pay the gas bill today" || changed.Notes != "Account 12" || changed.Due != "2026-12-13" {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	// No day is no day: Google is told to forget it.
	if changed, err = p.Update(t.Context(), "L1", "t1", tasks.Change{Title: "Pay the gas bill"}); err != nil || changed.Due != "" || changed.Notes != "" {
		t.Errorf("with no day %+v, %v", changed, err)
	}
	if _, err := p.Update(t.Context(), "L1", "t1", tasks.Change{Title: " "}); err == nil {
		t.Error("took away its title")
	}
	if _, err := p.Update(t.Context(), "L1", "t1", tasks.Change{Title: "x", Due: "soon"}); err == nil {
		t.Error("made it due on no date")
	}
}

func TestStepsListsAndMoving(t *testing.T) {
	g := lists()
	p := tasks.New(g)
	step, err := p.Add(t.Context(), "L1", tasks.Draft{Title: "Find the meter reading", Parent: "t1"})
	if err != nil || step.Parent != "t1" {
		t.Fatalf("step %+v, %v", step, err)
	}
	made, err := p.AddList(t.Context(), "  Garden ")
	if err != nil || made.Title != "Garden" || made.ID == "" {
		t.Fatalf("list %+v, %v", made, err)
	}
	if _, err := p.AddList(t.Context(), ""); err == nil {
		t.Error("made a list with no name")
	}
	moved, err := p.Move(t.Context(), "L1", "t1", made.ID)
	if err != nil || moved.ID != "t1" {
		t.Fatalf("moved %+v, %v", moved, err)
	}
	// Its steps go with it.
	var there []string
	for _, x := range g.List(made.ID).Tasks {
		there = append(there, x.ID)
	}
	if !slices.Contains(there, "t1") || !slices.Contains(there, "t4") || !slices.Contains(there, step.ID) {
		t.Errorf("in the new list: %v", there)
	}
	if _, err := p.Move(t.Context(), "L1", "t1", made.ID); !tasks.NotFound(err) {
		t.Errorf("moving it again from where it was: %v", err)
	}
}

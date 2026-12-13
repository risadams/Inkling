package accounts

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/tasks"
	"github.com/risadams/inkling/internal/taskstest"
)

func TestTasksAreAskedForOnlyWhenTurnedOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.tasks = taskstest.New(accounttest.Now,
			taskstest.List{ID: "L1", Title: "My Tasks", Tasks: []taskstest.Task{{ID: "t1", Title: "Pay the gas bill", Status: "needsAction", Position: "1"}}},
			taskstest.List{ID: "L2", Title: "Shopping"},
		)
		s, st := signedIn(t, r)
		defer s.stop()
		if st.Tasks || slices.Contains(r.google.asked, signin.Tasks) {
			t.Fatalf("the first sign-in asked for tasks: %q", r.google.asked)
		}
		if _, err := s.TaskLists(t.Context(), st.Name); !errors.Is(err, ErrTasksOff) {
			t.Fatalf("read tasks while off: %v", err)
		}

		on, err := s.UseTasks(t.Context(), st.Name, true)
		if err != nil || !on.Tasks || on.People {
			t.Fatalf("turned on: %+v, %v", on, err)
		}
		if !slices.Contains(r.google.asked, signin.Tasks) || slices.Contains(r.google.asked, signin.Contacts) {
			t.Errorf("asked for %q", r.google.asked)
		}
		settle(t, s)
		lists, err := s.TaskLists(t.Context(), st.Name)
		if err != nil || len(lists) != 2 || lists[0].Title != "My Tasks" || len(lists[0].Tasks) != 1 || len(lists[1].Tasks) != 0 {
			t.Fatalf("lists %+v, %v", lists, err)
		}

		made, err := s.AddTask(t.Context(), st.Name, "", tasks.Draft{Title: "Call the plumber", Due: "2026-12-15"})
		if err != nil || made.Due != "2026-12-15" {
			t.Fatalf("made %+v, %v", made, err)
		}
		if l := r.google.tasks.List("L1"); len(l.Tasks) != 2 || l.Tasks[0].ID != made.ID {
			t.Errorf("the first list holds %+v", l.Tasks)
		}
		if done, err := s.TaskDone(t.Context(), st.Name, "L1", made.ID, true); err != nil || !done.Done {
			t.Errorf("ticked off: %+v, %v", done, err)
		}
		changed, err := s.ChangeTask(t.Context(), st.Name, "L1", made.ID, tasks.Change{Title: "Call the plumber again", Notes: "The boiler"})
		if err != nil || changed.Title != "Call the plumber again" || changed.Due != "" {
			t.Errorf("changed: %+v, %v", changed, err)
		}
		step, err := s.AddTask(t.Context(), st.Name, "L1", tasks.Draft{Title: "Find the number", Parent: made.ID})
		if err != nil || step.Parent != made.ID {
			t.Errorf("step: %+v, %v", step, err)
		}
		garden, err := s.AddTaskList(t.Context(), st.Name, "Garden")
		if err != nil || garden.Title != "Garden" {
			t.Fatalf("new list: %+v, %v", garden, err)
		}
		if _, err := s.MoveTask(t.Context(), st.Name, "L1", made.ID, garden.ID); err != nil {
			t.Fatal(err)
		}
		if l := r.google.tasks.List(garden.ID); len(l.Tasks) != 2 {
			t.Errorf("the new list holds %+v", l.Tasks)
		}
		if err := s.DeleteTask(t.Context(), st.Name, garden.ID, made.ID); err != nil {
			t.Error(err)
		}

		mail, err := s.TaskFromMail(t.Context(), st.Name, "18c0ffee", "  Lease renewal ", "Ada Lovelace <ada@example.org>")
		if err != nil || mail.Title != "Lease renewal" || !strings.HasPrefix(mail.Notes, "From Ada Lovelace <ada@example.org>\nhttps://mail.google.com/mail/?authuser=user%40example.com#all/18c0ffee") {
			t.Errorf("made of mail: %+v, %v", mail, err)
		}

		// Both extras on: signing in again asks for both.
		if _, err := s.SuggestFromGoogle(t.Context(), st.Name, true); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(r.google.asked, signin.Tasks) || !slices.Contains(r.google.asked, signin.Contacts) {
			t.Errorf("turning suggestions on dropped Tasks: asked for %q", r.google.asked)
		}
		settle(t, s)
		if a := s.State().Accounts[0]; !a.Tasks || !a.People {
			t.Errorf("state %+v", a)
		}

		off, err := s.UseTasks(t.Context(), st.Name, false)
		if err != nil || off.Tasks || !off.People {
			t.Errorf("turned off: %+v, %v", off, err)
		}
		if _, err := s.TaskLists(t.Context(), st.Name); !errors.Is(err, ErrTasksOff) {
			t.Errorf("read tasks once off: %v", err)
		}
	})
}

func TestTurningTasksOnWithoutThePermissionLeavesThemOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s, st := signedIn(t, r)
		defer s.stop()
		r.google.grant = slices.Clone(signin.Scopes)
		on, err := s.UseTasks(t.Context(), st.Name, true)
		if !errors.Is(err, ErrNoTasks) || on.Tasks {
			t.Errorf("got %+v, %v", on, err)
		}
		settle(t, s)
	})
}

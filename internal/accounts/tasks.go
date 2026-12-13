package accounts

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/tasks"
)

// ErrTasksOff is returned when an account's tasks are asked for before Tasks are turned on.
var ErrTasksOff = errors.New("the account's Tasks aren't turned on")

// TaskList is a list of tasks, with its tasks.
type TaskList struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Tasks []tasks.Task `json:"tasks"`
}

// UseTasks turns showing the account's Google Tasks on or off. Turning them on signs the
// account in again, through the browser, asking to see and change its tasks too.
func (s *Service) UseTasks(ctx context.Context, name string, on bool) (Status, error) {
	return s.turn(ctx, name, "tasks", on)
}

// tasksOf is an account's tasks, if they are turned on and Google granted them.
func (s *Service) tasksOf(name string) (*tasks.Provider, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	y := s.syncs[name]
	s.mu.Unlock()
	if !ok {
		return nil, errors.New("there is no account " + name)
	}
	if !a.Tasks || y == nil {
		return nil, ErrTasksOff
	}
	y.mu.Lock()
	p, granted := y.tasks, y.granted
	y.mu.Unlock()
	if p == nil {
		return nil, errors.New("the account isn't connected yet")
	}
	if !slices.Contains(granted, signin.Tasks) {
		return nil, ErrTasksOff
	}
	return p, nil
}

// TaskLists gives the account's task lists, each with its tasks, those ticked off among them.
// It asks Google each time: nothing is kept.
func (s *Service) TaskLists(ctx context.Context, name string) ([]TaskList, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return nil, err
	}
	lists, err := p.Lists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TaskList, 0, len(lists))
	for _, l := range lists {
		found, err := p.Tasks(ctx, l.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, TaskList{ID: l.ID, Title: l.Title, Tasks: found})
	}
	return out, nil
}

// AddTask makes a task at the top of a list: the account's first list when list is "".
func (s *Service) AddTask(ctx context.Context, name, list string, d tasks.Draft) (tasks.Task, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return tasks.Task{}, err
	}
	if list == "" {
		list = tasks.Default
	}
	return p.Add(ctx, list, d)
}

// TaskFromMail makes a task of a conversation, at the top of the account's first list: its
// subject is the title, and the notes say whom it came from and link to it in Gmail.
func (s *Service) TaskFromMail(ctx context.Context, name, threadID, subject, from string) (tasks.Task, error) {
	s.mu.Lock()
	a, _ := s.book.byName(name)
	s.mu.Unlock()
	title := strings.TrimSpace(subject)
	if title == "" {
		title = "(No subject)"
	}
	var notes []string
	if from = strings.TrimSpace(from); from != "" {
		notes = append(notes, "From "+from)
	}
	if threadID != "" && a.Email != "" {
		notes = append(notes, "https://mail.google.com/mail/?authuser="+url.QueryEscape(a.Email)+"#all/"+url.PathEscape(threadID))
	}
	return s.AddTask(ctx, name, "", tasks.Draft{Title: title, Notes: strings.Join(notes, "\n")})
}

// TaskDone ticks a task off, or back on.
func (s *Service) TaskDone(ctx context.Context, name, list, id string, done bool) (tasks.Task, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return tasks.Task{}, err
	}
	return p.SetDone(ctx, list, id, done)
}

// ChangeTask changes a task's title, notes and the day it is due.
func (s *Service) ChangeTask(ctx context.Context, name, list, id string, c tasks.Change) (tasks.Task, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return tasks.Task{}, err
	}
	return p.Update(ctx, list, id, c)
}

// MoveTask moves a task, with its steps, to the top of another of the account's lists.
func (s *Service) MoveTask(ctx context.Context, name, list, id, to string) (tasks.Task, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return tasks.Task{}, err
	}
	return p.Move(ctx, list, id, to)
}

// AddTaskList makes a list of tasks for the account.
func (s *Service) AddTaskList(ctx context.Context, name, title string) (tasks.List, error) {
	p, err := s.tasksOf(name)
	if err != nil {
		return tasks.List{}, err
	}
	return p.AddList(ctx, title)
}

// DeleteTask deletes a task.
func (s *Service) DeleteTask(ctx context.Context, name, list, id string) error {
	p, err := s.tasksOf(name)
	if err != nil {
		return err
	}
	return p.Delete(ctx, list, id)
}

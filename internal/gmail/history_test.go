package gmail

import (
	"errors"
	"slices"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
)

func TestChangesComeInOrder(t *testing.T) {
	account := accounttest.New(1, accounttest.Size{Headers: 50})
	fake := gmailtest.New(account)
	fake.Hold(3)
	p := New(fake, quota.Gmail())
	ctx := t.Context()

	start, err := p.Position(ctx)
	if err != nil || start == "" {
		t.Fatalf("position %q, %v", start, err)
	}
	newest, older := account.Message(2), account.Message(10)
	fake.Arrive(1)                                    // the oldest held: message 2
	fake.Relabel(newest.ID, []string{"STARRED"}, nil) // starred
	fake.Relabel(older.ID, nil, []string{"INBOX"})    // archived
	fake.Delete(older.ID)                             // then deleted

	got, err := p.Changes(ctx, start)
	if err != nil {
		t.Fatal(err)
	}
	want := []mail.Change{
		// An added message carries its labels as they are now, as Gmail gives them.
		{Kind: mail.Added, Ref: mail.Ref{ID: newest.ID, ThreadID: newest.ThreadID}, Labels: append(slices.Clone(newest.Labels), "STARRED")},
		{Kind: mail.Labeled, Ref: mail.Ref{ID: newest.ID, ThreadID: newest.ThreadID}, Add: []string{"STARRED"}},
		{Kind: mail.Labeled, Ref: mail.Ref{ID: older.ID, ThreadID: older.ThreadID}, Remove: []string{"INBOX"}},
		{Kind: mail.Deleted, Ref: mail.Ref{ID: older.ID, ThreadID: older.ThreadID}},
	}
	if !slices.EqualFunc(got.Each, want, func(a, b mail.Change) bool {
		return a.Kind == b.Kind && a.Ref == b.Ref && slices.Equal(a.Add, b.Add) && slices.Equal(a.Remove, b.Remove) &&
			(a.Kind != mail.Added || slices.Equal(a.Labels, b.Labels))
	}) {
		t.Errorf("got %+v\nwant %+v", got.Each, want)
	}
	if got.To == start || got.To == "" {
		t.Errorf("the changes bring the account to %q, from %q", got.To, start)
	}
	if again, err := p.Changes(ctx, got.To); err != nil || len(again.Each) != 0 || again.To != got.To {
		t.Errorf("asking again from where they brought it: %+v, %v", again, err)
	}
}

func TestChangesComeEveryPage(t *testing.T) {
	account := accounttest.New(1, accounttest.Size{Headers: 700})
	fake := gmailtest.New(account)
	fake.Hold(650)
	p := New(fake, quota.Gmail())
	start, err := p.Position(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fake.Arrive(650)
	before := fake.Units()
	got, err := p.Changes(t.Context(), start)
	if err != nil || len(got.Each) != 650 {
		t.Fatalf("%d changes, %v", len(got.Each), err)
	}
	if spent := fake.Units() - before; spent != 2*gmailtest.CostHistory {
		t.Errorf("two pages cost %d units", spent)
	}
}

func TestChangesTooOldToKeep(t *testing.T) {
	fake := gmailtest.New(accounttest.New(1, accounttest.Size{Headers: 10}))
	p := New(fake, quota.Gmail())
	start, err := p.Position(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fake.Delete(accounttest.New(1, accounttest.Size{Headers: 10}).Message(0).ID)
	fake.Forget()
	if _, err := p.Changes(t.Context(), start); !errors.Is(err, mail.ErrTooOld) {
		t.Errorf("got %v", err)
	}
}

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

func settingsRig(t *testing.T, number int) (*Provider, *gmailtest.Gmail, *accounttest.Account) {
	t.Helper()
	account := accounttest.New(number, accounttest.Size{Headers: 10})
	fake := gmailtest.New(account)
	return New(fake, quota.Gmail()), fake, account
}

func TestTheAddressesTheAccountSendsAs(t *testing.T) {
	// Account 5 sends as its own address and two more.
	p, fake, account := settingsRig(t, 5)
	got, err := p.SendAs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(account.Identities) || len(got) < 2 {
		t.Fatalf("got %d identities, the account has %d", len(got), len(account.Identities))
	}
	for i, id := range got {
		want := account.Identities[i]
		if id.Email != want.Email || id.Name != want.Name || !id.Verified || id.Primary != (i == 0) || id.Default != (i == 0) {
			t.Errorf("identity %d: %+v, want %s <%s>", i, id, want.Name, want.Email)
		}
	}
	// The signature comes as plain text: Gmail's HTML, its line break and its entity read.
	if want := account.Identities[0].Name + "\nWritten in Inkling's tests"; got[0].Signature != want {
		t.Errorf("the signature is %q, want %q", got[0].Signature, want)
	}
	if got[1].Signature != "" {
		t.Errorf("an address without one has the signature %q", got[1].Signature)
	}
	if fake.Units() != gmailtest.CostSendAs {
		t.Errorf("spent %d units", fake.Units())
	}
}

func TestMakingAndDeletingALabel(t *testing.T) {
	p, fake, account := settingsRig(t, 1)
	made, err := p.CreateLabel(t.Context(), "Inkling check")
	if err != nil {
		t.Fatal(err)
	}
	if made.ID == "" || made.Name != "Inkling check" || made.System {
		t.Errorf("made %+v", made)
	}
	labels, err := p.Labels(t.Context())
	if err != nil || len(labels) != len(account.Labels)+1 || !slices.Contains(labels, made) {
		t.Errorf("after making it, %d labels (%v)", len(labels), err)
	}
	var e *Error
	if _, err := p.CreateLabel(t.Context(), "inkling CHECK"); !errors.As(err, &e) || e.Reason != "alreadyExists" {
		t.Errorf("making it twice: %v", err)
	}
	if err := p.DeleteLabel(t.Context(), made.ID); err != nil {
		t.Fatal(err)
	}
	if len(fake.Made()) != 0 {
		t.Errorf("left %v", fake.Made())
	}
	if err := p.DeleteLabel(t.Context(), made.ID); !errors.As(err, &e) || e.Status != 404 {
		t.Errorf("deleting it twice: %v", err)
	}
}

// A token without the permission is refused, and the refusal says so.
func TestAPermissionTheTokenLacksIsReported(t *testing.T) {
	p, fake, _ := settingsRig(t, 1)
	fake.Forbid("settings/sendAs", "labels")
	var e *Error
	if _, err := p.SendAs(t.Context()); !errors.As(err, &e) || e.Status != 403 || e.Reason != "insufficientPermissions" {
		t.Errorf("send-as: %v", err)
	}
	if _, err := p.CreateLabel(t.Context(), "x"); !errors.As(err, &e) || e.Reason != "insufficientPermissions" {
		t.Errorf("a label: %v", err)
	}
}

func TestMarkingAConversationRead(t *testing.T) {
	account := accounttest.New(1, accounttest.Small)
	fake := gmailtest.New(account)
	p := New(fake, quota.Gmail())
	var m accounttest.Message
	for n := 0; ; n++ {
		if m = account.Message(n); m.Has("UNREAD") && !m.Has("SPAM") && !m.Has("TRASH") {
			break
		}
	}
	start, err := p.Position(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	before := fake.Units()
	if err := p.ModifyThread(t.Context(), m.ThreadID, nil, []string{"UNREAD"}); err != nil {
		t.Fatal(err)
	}
	if spent := fake.Units() - before; spent != gmailtest.CostModify {
		t.Errorf("it cost %d units", spent)
	}
	changes, err := p.Changes(t.Context(), start)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range changes.Each {
		if c.Ref.ID == m.ID && c.Kind == mail.Labeled && slices.Equal(c.Remove, []string{"UNREAD"}) {
			found = true
		}
	}
	if !found {
		t.Errorf("Gmail's history doesn't show it read: %+v", changes.Each)
	}
	if err := p.ModifyThread(t.Context(), "no-such-thread", nil, []string{"UNREAD"}); err == nil {
		t.Error("a conversation that isn't there was marked read")
	}
}

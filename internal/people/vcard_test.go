package people_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/people"
)

func TestAContactIsWrittenAsAVCard(t *testing.T) {
	card := people.VCard(people.Contact{
		Name: "Maya Okafor", Emails: []string{"maya@example.com"}, Phones: []string{"+44 20 7946 0000"},
		Company: "Harbour Books; Ltd", Title: "Production editor", Notes: "Friday, always.\nNo exceptions." + strings.Repeat(" more", 20),
	})
	for _, want := range []string{
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Maya Okafor\r\nN:Okafor;Maya;;;\r\n",
		"EMAIL;TYPE=INTERNET:maya@example.com\r\n",
		"TEL:+44 20 7946 0000\r\n",
		"ORG:Harbour Books\\; Ltd\r\n",
		"TITLE:Production editor\r\n",
		"NOTE:Friday\\, always.\\nNo exceptions.",
		"END:VCARD\r\n",
	} {
		if !strings.Contains(card, want) {
			t.Errorf("the card lacks %q:\n%s", want, card)
		}
	}
	for _, l := range strings.Split(strings.TrimSuffix(card, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("a line of %d bytes: %q", len(l), l)
		}
	}
	// One with only an address is named by it.
	if card := people.VCard(people.Contact{Emails: []string{"jonas@example.org"}}); !strings.Contains(card, "FN:jonas@example.org\r\nN:;jonas@example.org;;;\r\n") {
		t.Errorf("no name:\n%s", card)
	}
}

func TestContactsAreChangedAtGoogle(t *testing.T) {
	g := newBook()
	p := people.New(g)
	made, err := p.Create(t.Context(), people.Details{Name: " Jonas Weber ", Emails: []string{"jonas@example.org", " "}, Company: "Lantern Rail"})
	if err != nil || made.Name != "Jonas Weber" || len(made.Emails) != 1 || made.Company != "Lantern Rail" || made.ResourceName == "" {
		t.Fatalf("made %+v, %v", made, err)
	}
	if _, err := p.Create(t.Context(), people.Details{}); err == nil {
		t.Error("made a contact with no name or address")
	}
	changed, err := p.Update(t.Context(), made.ResourceName, made.Etag, people.Details{Name: "Jonas Weber", Emails: []string{"jonas@example.org"}, Title: "Buyer", Notes: "Trains."})
	if err != nil || changed.Title != "Buyer" || changed.Notes != "Trains." || changed.Company != "" || changed.Etag == made.Etag {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	// Changed elsewhere since it was read: refused, and nothing changed.
	g.Touch(made.ResourceName)
	if _, err := p.Update(t.Context(), made.ResourceName, changed.Etag, people.Details{Name: "Someone else"}); !errors.Is(err, people.ErrChanged) {
		t.Errorf("a change to an old version: %v", err)
	}
	if now, _ := g.Contact(made.ResourceName); now.Name != "Jonas Weber" {
		t.Errorf("it was changed: %+v", now)
	}

	if err := p.Group(t.Context(), made.ResourceName, people.Starred, true); err != nil {
		t.Fatal(err)
	}
	label, err := p.AddGroup(t.Context(), " Printers ")
	if err != nil || label.Name != "Printers" {
		t.Fatalf("label %+v, %v", label, err)
	}
	if err := p.Group(t.Context(), made.ResourceName, label.ResourceName, true); err != nil {
		t.Fatal(err)
	}
	book, _ := p.Book(t.Context())
	var jonas people.Contact
	for _, c := range book {
		if c.ResourceName == made.ResourceName {
			jonas = c
		}
	}
	if !jonas.Starred || len(jonas.Groups) != 1 || jonas.Groups[0] != label.ResourceName {
		t.Errorf("after starring and labelling: %+v", jonas)
	}
	if err := p.Group(t.Context(), made.ResourceName, people.Starred, false); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(t.Context(), made.ResourceName); err != nil {
		t.Fatal(err)
	}
	if _, there := g.Contact(made.ResourceName); there {
		t.Error("still there once deleted")
	}
}

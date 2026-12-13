package gmail

import (
	"slices"
	"testing"
)

func TestMakingListingAndDeletingFilters(t *testing.T) {
	p, fake, _ := settingsRig(t, 1)
	none, err := p.Filters(t.Context())
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("filters %+v, %v", none, err)
	}
	made, err := p.CreateFilter(t.Context(), Filter{Criteria: Criteria{From: "  news@example.org ", HasAttachment: true}, Add: []string{"Label_7"}, Remove: []string{"INBOX", "UNREAD"}})
	if err != nil {
		t.Fatal(err)
	}
	if made.ID == "" || made.Criteria.From != "news@example.org" || !made.Criteria.HasAttachment || !slices.Equal(made.Remove, []string{"INBOX", "UNREAD"}) || !slices.Equal(made.Add, []string{"Label_7"}) {
		t.Errorf("made %+v", made)
	}
	if _, err := p.CreateFilter(t.Context(), Filter{Criteria: Criteria{From: "news@example.org", HasAttachment: true}, Add: []string{"Label_7"}, Remove: []string{"INBOX", "UNREAD"}}); err == nil {
		t.Error("made the same filter twice")
	}
	got, err := p.Filters(t.Context())
	if err != nil || len(got) != 1 || got[0].ID != made.ID || got[0].Forward != "" {
		t.Fatalf("filters %+v, %v", got, err)
	}
	if err := p.DeleteFilter(t.Context(), made.ID); err != nil {
		t.Fatal(err)
	}
	if left := fake.Filters(); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestAFilterNeedsCriteriaAndAnAction(t *testing.T) {
	p, fake, _ := settingsRig(t, 1)
	for _, f := range []Filter{
		{Criteria: Criteria{From: "  "}, Add: []string{"STARRED"}},
		{Criteria: Criteria{Subject: "Invoice"}},
		{Criteria: Criteria{Subject: "Invoice"}, Add: []string{"STARRED"}, Forward: "elsewhere@example.net"},
	} {
		if _, err := p.CreateFilter(t.Context(), f); err == nil {
			t.Errorf("made %+v", f)
		}
	}
	if len(fake.Filters()) != 0 {
		t.Error("Gmail was asked")
	}
}

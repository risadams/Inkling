package credentials

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/keychain"
)

// Made up. The ID is in the shape Google gives one; the secret is plainly not one, so that
// nothing that looks for leaked secrets mistakes it for a real one.
var client = Client{ID: "1234-test.apps.googleusercontent.com", Secret: "test-secret"}

func TestAClientIsKeptAndForgotten(t *testing.T) {
	keys := keychain.NewMemory()
	v := New(keys)
	if err := v.PutClient(Client{ID: " " + client.ID + "\n", Secret: client.Secret + " "}); err != nil {
		t.Fatal(err)
	}
	got, err := v.Client(client.ID)
	if err != nil || got != client {
		t.Errorf("got %+v, %v", got, err)
	}
	if err := v.DeleteClient(client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Client(client.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a forgotten client: %v", err)
	}
}

func TestAGrantIsKeptAndForgotten(t *testing.T) {
	v := New(keychain.NewMemory())
	g := Grant{Client: client.ID, Refresh: "test-refresh-token", Scopes: []string{"https://www.googleapis.com/auth/gmail.modify"}}
	if err := v.PutGrant("1", g); err != nil {
		t.Fatal(err)
	}
	got, err := v.Grant("1")
	if err != nil || !reflect.DeepEqual(got, g) {
		t.Errorf("got %+v, %v", got, err)
	}
	if !got.Has("https://www.googleapis.com/auth/gmail.modify") || got.Has("https://mail.google.com/") {
		t.Error("Has is wrong")
	}
	if _, err := v.Grant("2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another account's grant: %v", err)
	}
	if err := v.DeleteGrant("1"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Grant("1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a forgotten grant: %v", err)
	}
}

func TestWhatCantBeKept(t *testing.T) {
	v := New(keychain.NewMemory())
	for _, c := range []Client{
		{ID: "not-a-client", Secret: "s"},
		{ID: "123-abc.apps.googleusercontent.com.example.com", Secret: "s"},
		{ID: client.ID, Secret: "  "},
	} {
		if err := v.PutClient(c); err == nil {
			t.Errorf("kept the client %+v", c)
		}
	}
	for account, g := range map[string]Grant{
		"Account 1": {Client: client.ID, Refresh: "r"},
		"../store":  {Client: client.ID, Refresh: "r"},
		"1":         {Client: "", Refresh: "r"},
		"4":         {Client: "not-a-client", Refresh: "r"},
		"2":         {Client: client.ID, Refresh: ""},
		"3":         {Client: client.ID, Refresh: strings.Repeat("r", keychain.Most)},
	} {
		if err := v.PutGrant(account, g); err == nil {
			t.Errorf("kept the grant for %q", account)
		}
	}
}

// A Microsoft account's grant came from the user's Entra registration (ADR 0015).
func TestAGrantFromAnEntraRegistration(t *testing.T) {
	v := New(keychain.NewMemory())
	g := Grant{Client: "00000000-0000-0000-0000-000000000001", Refresh: "r"}
	if err := v.PutGrant("1", g); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Grant("1"); err != nil || got.Client != g.Client {
		t.Errorf("%+v %v", got, err)
	}
}

// A grant with every permission Inkling asks for, and a refresh token far longer than
// Google's, still fits one keychain entry on every system.
func TestAGrantFitsTheKeychain(t *testing.T) {
	v := New(keychain.NewMemory())
	g := Grant{
		Client:  client.ID,
		Refresh: strings.Repeat("x", 512),
		Scopes: []string{
			"https://www.googleapis.com/auth/gmail.modify",
			"https://www.googleapis.com/auth/calendar.calendarlist.readonly",
			"https://www.googleapis.com/auth/calendar.events",
			"openid", "email",
		},
	}
	if err := v.PutGrant("1", g); err != nil {
		t.Error(err)
	}
}

// Credentials go to the keychain under names of their own, apart from the store's keys.
func TestTheNamesAreTheirOwn(t *testing.T) {
	keys := keychain.NewMemory()
	v := New(keys)
	if err := v.PutClient(client); err != nil {
		t.Fatal(err)
	}
	if err := v.PutGrant("1", Grant{Client: client.ID, Refresh: "r"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"oauth/client/" + client.ID, "oauth/grant/1"} {
		if _, err := keys.Get(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := keys.Get("store/1"); !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("the store's key: %v", err)
	}
}

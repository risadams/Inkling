// Package signin signs an account in to Google through the user's own browser (ADR 0003).
//
// Inkling never shows a Google password field. It opens Google's consent page in the browser,
// with a PKCE challenge, and waits on a loopback address (internal/door) for the browser to
// come back with a code. It trades the code for tokens with Google, through a client from
// internal/door, and keeps the refresh token in the keychain (internal/credentials). The
// OAuth client is the user's own: none is compiled in.
package signin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/credentials"
)

// Google's addresses for signing in. The consent page opens in the user's browser; Inkling
// itself talks only to oauth2.googleapis.com, which internal/door lets requests out to.
const (
	ConsentPage = "https://accounts.google.com/o/oauth2/v2/auth"
	TokenURL    = "https://oauth2.googleapis.com/token"
	RevokeURL   = "https://oauth2.googleapis.com/revoke"
)

// The permissions Inkling asks for: the narrowest that work (ADR 0003). openid and email name
// the account that signed in.
const (
	GmailModify  = "https://www.googleapis.com/auth/gmail.modify"
	CalendarList = "https://www.googleapis.com/auth/calendar.calendarlist.readonly"
	Events       = "https://www.googleapis.com/auth/calendar.events"
)

// The permissions asked for only when the user turns a feature on for an account: reading its
// contacts and its organisation's directory, for suggestions from Google (ADR 0012); its
// Google Tasks (ADR 0013); its calendars' colour labels; and its Gmail filters.
const (
	// Contacts is reading and changing the account's contacts, for People (ADR 0018).
	Contacts = "https://www.googleapis.com/auth/contacts"
	// ContactsReadOnly is reading them alone: what Inkling asked for before ADR 0018. An
	// account that granted it reads its contacts and changes none until it is asked again.
	ContactsReadOnly = "https://www.googleapis.com/auth/contacts.readonly"
	Directory        = "https://www.googleapis.com/auth/directory.readonly"
	// Tasks is reading and changing the account's Google Tasks, asked for only when the user
	// turns Tasks on.
	Tasks = "https://www.googleapis.com/auth/tasks"
	// CalendarLabels is reading calendars' own settings, where their custom colour labels for
	// events are kept, asked for only when the user turns colour labels on (ADR 0009).
	CalendarLabels = "https://www.googleapis.com/auth/calendar.calendars.readonly"
	// GmailFilters is reading and changing Gmail's filters, among its basic settings, asked
	// for only when the user turns filters on. Google classes it as restricted, as it does
	// gmail.modify.
	GmailFilters = "https://www.googleapis.com/auth/gmail.settings.basic"
)

// Scopes is everything Inkling asks for at every sign-in.
var Scopes = []string{"openid", "email", GmailModify, CalendarList, Events}

// Client sends a request. A client that internal/door made is one.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Answer is where the browser comes back to: internal/door's Loopback.
type Answer interface {
	Address() string
	Wait(ctx context.Context) (url.Values, error)
	Close() error
}

// Flow is one sign-in.
type Flow struct {
	// The user's own OAuth client.
	OAuth credentials.Client
	// HTTP reaches Google's token address: a client from internal/door.
	HTTP Client
	// Listen starts waiting for the browser: internal/door's Loopback.
	Listen func() (Answer, error)
	// Open opens a page in the user's browser.
	Open func(address string) error
	// Hint is the address of the account to sign in, if known: Google then offers it first.
	Hint string
	// Extra is what to ask for beside Scopes, such as Contacts.
	Extra []string
}

// Result is what a sign-in gives.
type Result struct {
	// Grant is what to keep in the keychain.
	Grant credentials.Grant
	// Access is the access token, and Expiry when it runs out. Neither is kept.
	Access string
	Expiry time.Time
	// Email is the address of the account that signed in.
	Email string
	// Missing lists what was asked for and not granted. Google lets the user turn down some
	// permissions and keep the rest.
	Missing []string
}

// ErrDeclined is returned when the user turned the sign-in down.
var ErrDeclined = errors.New("signin: the sign-in was turned down")

// ErrRevoked is returned when a refresh token no longer works: the user took Inkling's access
// away, or Google ended it. The account has to sign in again.
var ErrRevoked = errors.New("signin: the account has to sign in again")

// Run signs in. It returns when the browser comes back, or when ctx ends.
func (f Flow) Run(ctx context.Context) (Result, error) {
	verifier, err := random(32)
	if err != nil {
		return Result{}, err
	}
	state, err := random(16)
	if err != nil {
		return Result{}, err
	}
	answer, err := f.Listen()
	if err != nil {
		return Result{}, fmt.Errorf("signin: can't wait for the browser: %w", err)
	}
	defer func() { _ = answer.Close() }()

	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {f.OAuth.ID},
		"redirect_uri":          {answer.Address()},
		"response_type":         {"code"},
		"scope":                 {strings.Join(append(slices.Clone(Scopes), f.Extra...), " ")},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {state},
		"access_type":           {"offline"}, // for a refresh token
		"prompt":                {"consent"}, // and a fresh one each time
	}
	if f.Hint != "" {
		q.Set("login_hint", f.Hint)
	}
	if err := f.Open(ConsentPage + "?" + q.Encode()); err != nil {
		return Result{}, fmt.Errorf("signin: can't open the browser: %w", err)
	}

	back, err := answer.Wait(ctx)
	if err != nil {
		return Result{}, err
	}
	if subtle.ConstantTimeCompare([]byte(back.Get("state")), []byte(state)) != 1 {
		return Result{}, errors.New("signin: the browser came back from a sign-in this wasn't")
	}
	if e := back.Get("error"); e != "" {
		if e == "access_denied" {
			return Result{}, ErrDeclined
		}
		return Result{}, fmt.Errorf("signin: Google said %q", e)
	}
	code := back.Get("code")
	if code == "" {
		return Result{}, errors.New("signin: the browser came back without a code")
	}

	t, err := f.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {answer.Address()},
	})
	if err != nil {
		return Result{}, err
	}
	if t.Refresh == "" {
		return Result{}, errors.New("signin: Google gave no refresh token")
	}
	email, err := emailOf(t.IDToken)
	if err != nil {
		return Result{}, err
	}
	granted := strings.Fields(t.Scope)
	r := Result{
		Grant:  credentials.Grant{Client: f.OAuth.ID, Refresh: t.Refresh, Scopes: granted},
		Access: t.Access, Expiry: t.expiry(),
		Email: email,
	}
	for _, s := range Scopes {
		if !slices.Contains(granted, s) && s != "openid" && s != "email" {
			r.Missing = append(r.Missing, s)
		}
	}
	return r, nil
}

// Token is a fresh access token.
type Token struct {
	Access string
	Expiry time.Time
}

// Refresh gets a fresh access token with an account's grant.
func Refresh(ctx context.Context, client Client, oauth credentials.Client, g credentials.Grant) (Token, error) {
	if oauth.ID != g.Client {
		return Token{}, fmt.Errorf("signin: the account signed in with another client")
	}
	t, err := Flow{OAuth: oauth, HTTP: client}.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {g.Refresh},
	})
	if err != nil {
		return Token{}, err
	}
	return Token{Access: t.Access, Expiry: t.expiry()}, nil
}

// Revoke takes Inkling's access to an account away, as removing the account does (ADR 0003).
// A token Google no longer knows is taken as revoked already.
func Revoke(ctx context.Context, client Client, refresh string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, RevokeURL, strings.NewReader(url.Values{"token": {refresh}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode == http.StatusOK {
		return nil
	}
	e := readError(r.Body)
	if r.StatusCode == http.StatusBadRequest && e.Code == "invalid_token" {
		return nil
	}
	return fmt.Errorf("signin: revoking: %d %s", r.StatusCode, e)
}

// tokens is Google's answer from its token address.
type tokens struct {
	Access    string `json:"access_token"`
	ExpiresIn int    `json:"expires_in"`
	Refresh   string `json:"refresh_token"`
	Scope     string `json:"scope"`
	IDToken   string `json:"id_token"`
	Type      string `json:"token_type"`
}

func (t tokens) expiry() time.Time { return time.Now().Add(time.Duration(t.ExpiresIn) * time.Second) }

// token asks Google's token address, with the client's ID and secret.
func (f Flow) token(ctx context.Context, form url.Values) (tokens, error) {
	form.Set("client_id", f.OAuth.ID)
	form.Set("client_secret", f.OAuth.Secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := f.HTTP.Do(req)
	if err != nil {
		return tokens{}, err
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		e := readError(r.Body)
		if e.Code == "invalid_grant" && form.Get("grant_type") == "refresh_token" {
			return tokens{}, ErrRevoked
		}
		return tokens{}, fmt.Errorf("signin: Google's token address said %d %s", r.StatusCode, e)
	}
	var t tokens
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&t); err != nil {
		return tokens{}, fmt.Errorf("signin: Google's tokens can't be read: %w", err)
	}
	if t.Access == "" || !strings.EqualFold(t.Type, "Bearer") {
		return tokens{}, errors.New("signin: Google gave no access token")
	}
	return t, nil
}

type oauthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func (e oauthError) String() string { return strings.TrimSpace(e.Code + " " + e.Description) }

func readError(body io.Reader) oauthError {
	var e oauthError
	_ = json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&e)
	return e
}

// emailOf reads the account's address out of the ID token. The token came straight from
// Google's token address over TLS, which OpenID Connect accepts in place of checking its
// signature (Core 1.0, section 3.1.3.7).
func emailOf(idToken string) (string, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return "", errors.New("signin: Google gave no ID token: was openid asked for?")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", fmt.Errorf("signin: the ID token can't be read: %w", err)
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
		Issuer   string `json:"iss"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", fmt.Errorf("signin: the ID token can't be read: %w", err)
	}
	if claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com" {
		return "", fmt.Errorf("signin: the ID token is from %q, not Google", claims.Issuer)
	}
	if claims.Email == "" || !claims.Verified {
		return "", errors.New("signin: Google didn't say which address signed in")
	}
	return claims.Email, nil
}

func random(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	if n == 32 {
		return base64.RawURLEncoding.EncodeToString(b), nil // a PKCE verifier: 43 characters
	}
	return hex.EncodeToString(b), nil
}

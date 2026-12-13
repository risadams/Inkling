package signin

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/risadams/inkling/internal/credentials"
)

// Microsoft's addresses for signing in, for any work, school or personal account (ADR 0015).
// The consent page opens in the user's browser; Inkling itself talks only to the token
// address, which internal/door lets requests out to.
const (
	MicrosoftConsentPage = "https://login.microsoftonline.com/common/oauth2/v2.0/authorize"
	MicrosoftTokenURL    = "https://login.microsoftonline.com/common/oauth2/v2.0/token"
)

// MicrosoftScopes is what Inkling asks Microsoft for: reading mail over IMAP and sending it
// over SMTP, a refresh token, and the address that signed in.
var MicrosoftScopes = []string{"openid", "email", "offline_access", "https://outlook.office.com/IMAP.AccessAsUser.All", "https://outlook.office.com/SMTP.Send"}

// MicrosoftFlow is one sign-in with Microsoft, through the app the user registered in their
// own Microsoft Entra tenant: a public client, which has no secret, so the flow rests on PKCE.
type MicrosoftFlow struct {
	// ClientID is the user's registration's application (client) ID.
	ClientID string
	// HTTP reaches Microsoft's token address: a client from internal/door.
	HTTP Client
	// Listen starts waiting for the browser: internal/door's Loopback.
	Listen func() (Answer, error)
	// Open opens a page in the user's browser.
	Open func(address string) error
	// Hint is the address of the account to sign in, if known.
	Hint string
}

// Run signs in. It returns when the browser comes back, or when ctx ends. The result's grant
// names the client it was given to.
func (f MicrosoftFlow) Run(ctx context.Context) (Result, error) {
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
		"client_id":             {f.ClientID},
		"redirect_uri":          {answer.Address()},
		"response_type":         {"code"},
		"response_mode":         {"query"},
		"scope":                 {strings.Join(MicrosoftScopes, " ")},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {state},
		"prompt":                {"select_account"},
	}
	if f.Hint != "" {
		q.Set("login_hint", f.Hint)
	}
	if err := f.Open(MicrosoftConsentPage + "?" + q.Encode()); err != nil {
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
		return Result{}, fmt.Errorf("signin: Microsoft said %q: %s", e, back.Get("error_description"))
	}
	code := back.Get("code")
	if code == "" {
		return Result{}, errors.New("signin: the browser came back without a code")
	}
	t, err := microsoftToken(ctx, f.HTTP, f.ClientID, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {answer.Address()},
	})
	if err != nil {
		return Result{}, err
	}
	if t.Refresh == "" {
		return Result{}, errors.New("signin: Microsoft gave no refresh token")
	}
	email, err := microsoftEmailOf(t.IDToken)
	if err != nil {
		return Result{}, err
	}
	granted := strings.Fields(t.Scope)
	r := Result{
		Grant:  credentials.Grant{Client: f.ClientID, Refresh: t.Refresh, Scopes: granted},
		Access: t.Access, Expiry: t.expiry(),
		Email: email,
	}
	for _, s := range MicrosoftScopes[3:] {
		if !hasScope(granted, s) {
			r.Missing = append(r.Missing, s)
		}
	}
	return r, nil
}

// hasScope says whether Microsoft granted a scope. It names Outlook's scopes in its answer
// with or without their resource, and in any case.
func hasScope(granted []string, scope string) bool {
	short := scope[strings.LastIndexByte(scope, '/')+1:]
	for _, g := range granted {
		if strings.EqualFold(g, scope) || strings.EqualFold(g, short) {
			return true
		}
	}
	return false
}

// MicrosoftRefresh gets a fresh access token with an account's grant. Microsoft hands out a
// new refresh token each time, to keep in place of the old one; it is "" when it didn't.
func MicrosoftRefresh(ctx context.Context, client Client, clientID string, g credentials.Grant) (Token, string, error) {
	if clientID != g.Client {
		return Token{}, "", fmt.Errorf("signin: the account signed in with another registration")
	}
	t, err := microsoftToken(ctx, client, clientID, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {g.Refresh},
		"scope":         {strings.Join(MicrosoftScopes, " ")},
	})
	if err != nil {
		return Token{}, "", err
	}
	return Token{Access: t.Access, Expiry: t.expiry()}, t.Refresh, nil
}

// microsoftToken asks Microsoft's token address, as a public client: with its ID, no secret.
func microsoftToken(ctx context.Context, client Client, clientID string, form url.Values) (tokens, error) {
	form.Set("client_id", clientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, MicrosoftTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := client.Do(req)
	if err != nil {
		return tokens{}, err
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		e := readError(r.Body)
		if e.Code == "invalid_grant" && form.Get("grant_type") == "refresh_token" {
			return tokens{}, ErrRevoked
		}
		return tokens{}, fmt.Errorf("signin: Microsoft's token address said %d %s", r.StatusCode, e)
	}
	var t tokens
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&t); err != nil {
		return tokens{}, fmt.Errorf("signin: Microsoft's tokens can't be read: %w", err)
	}
	if t.Access == "" || !strings.EqualFold(t.Type, "Bearer") {
		return tokens{}, errors.New("signin: Microsoft gave no access token")
	}
	return t, nil
}

// microsoftEmailOf reads the account's address out of the ID token, which came straight from
// Microsoft's token address over TLS (OpenID Connect Core 1.0, section 3.1.3.7). A work or
// school account may have no email claim: its sign-in name is then its address. The servers
// check the address against the token anyway, at every sign-in.
func microsoftEmailOf(idToken string) (string, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return "", errors.New("signin: Microsoft gave no ID token: was openid asked for?")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", fmt.Errorf("signin: the ID token can't be read: %w", err)
	}
	var claims struct {
		Email     string `json:"email"`
		Preferred string `json:"preferred_username"`
		Issuer    string `json:"iss"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", fmt.Errorf("signin: the ID token can't be read: %w", err)
	}
	if !strings.HasPrefix(claims.Issuer, "https://login.microsoftonline.com/") || !strings.HasSuffix(claims.Issuer, "/v2.0") {
		return "", fmt.Errorf("signin: the ID token is from %q, not Microsoft", claims.Issuer)
	}
	email := claims.Email
	if email == "" {
		email = claims.Preferred
	}
	if !strings.Contains(email, "@") {
		return "", errors.New("signin: Microsoft didn't say which address signed in")
	}
	return strings.ToLower(email), nil
}

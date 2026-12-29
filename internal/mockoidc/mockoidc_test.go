package mockoidc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	testClientID    = "test-client"
	testRedirectURI = "http://localhost:8080/auth/callback/auth0"
)

// startServer runs the mock on a real listener so its issuer matches the URL
// clients reach it on, as go-oidc's discovery requires.
func startServer(t *testing.T, users []User) (*httptest.Server, *oauth2.Config, *oidc.Provider) {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	ts.Start()
	t.Cleanup(ts.Close)

	srv, err := New(ts.URL, users)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts.Config.Handler = srv

	provider, err := oidc.NewProvider(context.Background(), ts.URL)
	if err != nil {
		t.Fatalf("discovery failed: %v", err)
	}
	return ts, &oauth2.Config{
		ClientID:     testClientID,
		ClientSecret: "anything",
		Endpoint:     provider.Endpoint(),
		RedirectURL:  testRedirectURI,
		Scopes:       []string{oidc.ScopeOpenID, "profile"},
	}, provider
}

// authorize requests authURL without following redirects.
func authorize(t *testing.T, authURL string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(authURL)
	if err != nil {
		t.Fatalf("authorize request failed: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// callbackCode extracts the code from an authorize redirect, checking that it
// goes back to the client's redirect URI with the state intact.
func callbackCode(t *testing.T, resp *http.Response, wantState string) string {
	t.Helper()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("authorize status = %d, want %d", resp.StatusCode, http.StatusFound)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("bad Location header: %v", err)
	}
	if got := loc.Scheme + "://" + loc.Host + loc.Path; got != testRedirectURI {
		t.Errorf("redirected to %q, want %q", got, testRedirectURI)
	}
	if got := loc.Query().Get("state"); got != wantState {
		t.Errorf("state = %q, want %q", got, wantState)
	}
	code := loc.Query().Get("code")
	if code == "" {
		t.Fatal("redirect carried no code")
	}
	return code
}

// The flow the app runs: a single configured user is signed in with no
// interaction, and the resulting ID token verifies and carries their profile.
func TestSingleUserSignsInWithoutInteraction(t *testing.T) {
	_, cfg, provider := startServer(t, DefaultUsers)
	ctx := context.Background()

	// prompt=login is what the app sends; it must not bring back a login form.
	authURL := cfg.AuthCodeURL("state-123",
		oauth2.SetAuthURLParam("prompt", "login"),
		oauth2.SetAuthURLParam("nonce", "nonce-456"),
	)
	code := callbackCode(t, authorize(t, authURL), "state-123")

	token, err := cfg.Exchange(ctx, code)
	if err != nil {
		t.Fatalf("exchange failed: %v", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		t.Fatal("token response had no id_token")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: testClientID}).Verify(ctx, rawIDToken)
	if err != nil {
		t.Fatalf("id token did not verify: %v", err)
	}
	if idToken.Nonce != "nonce-456" {
		t.Errorf("nonce = %q, want %q", idToken.Nonce, "nonce-456")
	}

	var claims User
	if err := idToken.Claims(&claims); err != nil {
		t.Fatalf("failed to read claims: %v", err)
	}
	if claims != DefaultUsers[0] {
		t.Errorf("claims = %+v, want %+v", claims, DefaultUsers[0])
	}

	// A code can only be redeemed once.
	if _, err := cfg.Exchange(ctx, code); err == nil {
		t.Error("second exchange of the same code succeeded")
	}
}

// With several users the authorize endpoint shows a picker whose links
// complete the flow as the chosen user.
func TestMultipleUsersShowPicker(t *testing.T) {
	users := []User{
		{Sub: "auth0|alice", Nickname: "Alice"},
		{Sub: "auth0|bob", Nickname: "Bob"},
	}
	ts, cfg, provider := startServer(t, users)
	ctx := context.Background()

	authURL := cfg.AuthCodeURL("state-123")
	resp := authorize(t, authURL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body, _ := io.ReadAll(resp.Body)
	for _, u := range users {
		if !strings.Contains(string(body), u.Nickname) {
			t.Errorf("picker does not list %q", u.Nickname)
		}
	}
	if strings.Contains(string(body), "<input") {
		t.Error("picker contains a form input")
	}
	if !strings.Contains(string(body), `href="/authorize?`) || !strings.Contains(string(body), "mock_user=1") {
		t.Fatalf("picker has no link for the second user:\n%s", body)
	}

	// Follow the second user's link.
	picked, _ := url.Parse(authURL)
	q := picked.Query()
	q.Set("mock_user", "1")
	code := callbackCode(t, authorize(t, ts.URL+"/authorize?"+q.Encode()), "state-123")

	token, err := cfg.Exchange(ctx, code)
	if err != nil {
		t.Fatalf("exchange failed: %v", err)
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: testClientID}).Verify(ctx, token.Extra("id_token").(string))
	if err != nil {
		t.Fatalf("id token did not verify: %v", err)
	}
	if idToken.Subject != "auth0|bob" {
		t.Errorf("subject = %q, want %q", idToken.Subject, "auth0|bob")
	}
}

func TestTokenRejectsMismatchedRequests(t *testing.T) {
	_, cfg, _ := startServer(t, DefaultUsers)
	ctx := context.Background()

	t.Run("different client", func(t *testing.T) {
		code := callbackCode(t, authorize(t, cfg.AuthCodeURL("s")), "s")
		other := *cfg
		other.ClientID = "someone-else"
		if _, err := other.Exchange(ctx, code); err == nil {
			t.Error("exchange succeeded for a client the code was not issued to")
		}
	})

	t.Run("different redirect uri", func(t *testing.T) {
		code := callbackCode(t, authorize(t, cfg.AuthCodeURL("s")), "s")
		if _, err := cfg.Exchange(ctx, code, oauth2.SetAuthURLParam("redirect_uri", "http://localhost:9999/other")); err == nil {
			t.Error("exchange succeeded with a redirect_uri that differs from the authorization request")
		}
	})

	t.Run("pkce", func(t *testing.T) {
		verifier := oauth2.GenerateVerifier()
		authURL := cfg.AuthCodeURL("s", oauth2.S256ChallengeOption(verifier))

		code := callbackCode(t, authorize(t, authURL), "s")
		if _, err := cfg.Exchange(ctx, code, oauth2.VerifierOption("wrong-verifier")); err == nil {
			t.Error("exchange succeeded with the wrong code_verifier")
		}

		code = callbackCode(t, authorize(t, authURL), "s")
		if _, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier)); err != nil {
			t.Errorf("exchange failed with the right code_verifier: %v", err)
		}
	})
}

func TestAuthorizeRejectsBadRequests(t *testing.T) {
	ts, _, _ := startServer(t, DefaultUsers)

	for name, query := range map[string]string{
		"no redirect uri":   "client_id=c&response_type=code",
		"relative redirect": "client_id=c&response_type=code&redirect_uri=/callback",
		"no client id":      "response_type=code&redirect_uri=" + url.QueryEscape(testRedirectURI),
		"implicit flow":     "client_id=c&response_type=token&redirect_uri=" + url.QueryEscape(testRedirectURI),
	} {
		t.Run(name, func(t *testing.T) {
			resp := authorize(t, ts.URL+"/authorize?"+query)
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
			}
		})
	}
}

func TestParseUsers(t *testing.T) {
	users, err := ParseUsers("  ")
	if err != nil || len(users) != 1 || users[0] != DefaultUsers[0] {
		t.Errorf("empty input = %+v, %v; want the default user", users, err)
	}

	users, err = ParseUsers(`[{"sub":"auth0|a","nickname":"A"},{"sub":"auth0|b"}]`)
	if err != nil || len(users) != 2 || users[1].Sub != "auth0|b" {
		t.Errorf("valid input = %+v, %v", users, err)
	}

	for name, raw := range map[string]string{
		"not json":    "nope",
		"empty array": "[]",
		"missing sub": `[{"nickname":"A"}]`,
	} {
		if _, err := ParseUsers(raw); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

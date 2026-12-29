// Package mockoidc is a tiny OpenID Connect provider for local development.
//
// It implements just enough of the authorization code flow for the app's Auth0
// integration to work against it, and it never asks for credentials: with one
// configured user the authorize endpoint redirects straight back with a code,
// and with several it shows a one-click account picker.
//
// It signs tokens with a key generated at startup and accepts any client ID
// and secret, so it must never be exposed beyond a development machine.
package mockoidc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	codeTTL  = time.Minute
	tokenTTL = time.Hour
)

// User is an identity the mock can sign in as. The fields mirror the ID token
// claims the app reads.
type User struct {
	Sub      string `json:"sub"`
	Nickname string `json:"nickname,omitempty"`
	Picture  string `json:"picture,omitempty"`
}

// DefaultUsers is used when no users are configured. The subject matches the
// user the previous mock shipped with, so existing local data stays attached.
var DefaultUsers = []User{{
	Sub:      "auth0|mock-user-001",
	Nickname: "Test User",
	Picture:  "https://api.dicebear.com/7.x/avataaars/svg?seed=mock-user-001",
}}

// ParseUsers decodes a JSON array of users, falling back to DefaultUsers when
// raw is empty.
func ParseUsers(raw string) ([]User, error) {
	if strings.TrimSpace(raw) == "" {
		return DefaultUsers, nil
	}
	var users []User
	if err := json.Unmarshal([]byte(raw), &users); err != nil {
		return nil, fmt.Errorf("users must be a JSON array of {sub, nickname, picture}: %w", err)
	}
	if len(users) == 0 {
		return nil, errors.New("users must not be empty")
	}
	for i, u := range users {
		if u.Sub == "" {
			return nil, fmt.Errorf("user %d has no sub", i)
		}
	}
	return users, nil
}

// grant is what an issued authorization code can be redeemed for.
type grant struct {
	user          User
	clientID      string
	redirectURI   string
	nonce         string
	codeChallenge string
	expires       time.Time
}

// Server is the mock provider. Create one with New and serve it as an
// http.Handler.
type Server struct {
	issuer string
	users  []User
	key    *rsa.PrivateKey
	keyID  string
	mux    *http.ServeMux

	mu    sync.Mutex
	codes map[string]grant
}

// New returns a provider that identifies itself as issuer, which must be the
// URL clients reach it on.
func New(issuer string, users []User) (*Server, error) {
	if len(users) == 0 {
		return nil, errors.New("at least one user is required")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate signing key: %w", err)
	}
	s := &Server{
		issuer: strings.TrimSuffix(issuer, "/"),
		users:  users,
		key:    key,
		// A fresh key ID per start makes clients refetch the key set after a
		// restart instead of failing verification against a cached one.
		keyID: randomString(8),
		codes: map[string]grant{},
	}
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /.well-known/openid-configuration", s.handleDiscovery)
	s.mux.HandleFunc("GET /jwks", s.handleJWKS)
	s.mux.HandleFunc("GET /authorize", s.handleAuthorize)
	s.mux.HandleFunc("POST /token", s.handleToken)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                s.issuer,
		"authorization_endpoint":                s.issuer + "/authorize",
		"token_endpoint":                        s.issuer + "/token",
		"jwks_uri":                              s.issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post", "none"},
		"code_challenge_methods_supported":      []string{"S256", "plain"},
		"claims_supported":                      []string{"sub", "nickname", "picture"},
	})
}

func (s *Server) handleJWKS(w http.ResponseWriter, _ *http.Request) {
	pub := s.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": s.keyID,
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}},
	})
}

func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	redirectURI, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || !redirectURI.IsAbs() {
		http.Error(w, "redirect_uri is missing or invalid", http.StatusBadRequest)
		return
	}
	if q.Get("client_id") == "" {
		http.Error(w, "client_id is required", http.StatusBadRequest)
		return
	}
	if q.Get("response_type") != "code" {
		http.Error(w, "only response_type=code is supported", http.StatusBadRequest)
		return
	}

	user, ok := s.chooseUser(q)
	if !ok {
		s.renderPicker(w, r)
		return
	}

	code := randomString(24)
	s.mu.Lock()
	now := time.Now()
	for c, g := range s.codes {
		if now.After(g.expires) {
			delete(s.codes, c)
		}
	}
	s.codes[code] = grant{
		user:          user,
		clientID:      q.Get("client_id"),
		redirectURI:   q.Get("redirect_uri"),
		nonce:         q.Get("nonce"),
		codeChallenge: challengeFor(q),
		expires:       now.Add(codeTTL),
	}
	s.mu.Unlock()

	back := redirectURI.Query()
	back.Set("code", code)
	if state := q.Get("state"); state != "" {
		back.Set("state", state)
	}
	redirectURI.RawQuery = back.Encode()
	http.Redirect(w, r, redirectURI.String(), http.StatusFound)
}

// chooseUser picks the user to sign in as: the only one configured, or the one
// selected from the picker. It reports false when the picker must be shown.
func (s *Server) chooseUser(q url.Values) (User, bool) {
	if len(s.users) == 1 {
		return s.users[0], true
	}
	i, err := strconv.Atoi(q.Get("mock_user"))
	if err != nil || i < 0 || i >= len(s.users) {
		return User{}, false
	}
	return s.users[i], true
}

var pickerTmpl = template.Must(template.New("picker").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Mock sign in</title>
<style>
  body { font-family: system-ui, sans-serif; background: #f4f5f7; color: #172b4d; margin: 0; }
  main { max-width: 22rem; margin: 12vh auto; padding: 0 1rem; }
  h1 { font-size: 1.25rem; margin: 0 0 .25rem; }
  p { margin: 0 0 1rem; color: #5e6c84; font-size: .875rem; }
  a { display: flex; align-items: center; gap: .75rem; padding: .75rem 1rem; margin-bottom: .5rem;
      background: #fff; border: 1px solid #dfe1e6; border-radius: .5rem; color: inherit; text-decoration: none; }
  a:hover, a:focus { border-color: #0052cc; }
  img, .blank { width: 2rem; height: 2rem; border-radius: 50%; background: #dfe1e6; flex: none; }
  small { display: block; color: #5e6c84; }
</style>
</head>
<body>
<main>
  <h1>Sign in as</h1>
  <p>Mock OIDC provider — local development only.</p>
  {{range .}}
  <a href="{{.Href}}">
    {{if .Picture}}<img src="{{.Picture}}" alt="">{{else}}<span class="blank"></span>{{end}}
    <span>{{if .Nickname}}{{.Nickname}}{{else}}{{.Sub}}{{end}}<small>{{.Sub}}</small></span>
  </a>
  {{end}}
</main>
</body>
</html>
`))

type pickerEntry struct {
	User
	Href string
}

// renderPicker lists the configured users as links back to the same authorize
// request with one of them selected.
func (s *Server) renderPicker(w http.ResponseWriter, r *http.Request) {
	entries := make([]pickerEntry, len(s.users))
	for i, u := range s.users {
		q := r.URL.Query()
		q.Set("mock_user", strconv.Itoa(i))
		entries[i] = pickerEntry{User: u, Href: "/authorize?" + q.Encode()}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pickerTmpl.Execute(w, entries)
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, "invalid_request", "malformed form body")
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		tokenError(w, "unsupported_grant_type", "only authorization_code is supported")
		return
	}

	code := r.PostForm.Get("code")
	s.mu.Lock()
	g, ok := s.codes[code]
	delete(s.codes, code) // codes are single use
	s.mu.Unlock()
	if !ok || time.Now().After(g.expires) {
		tokenError(w, "invalid_grant", "unknown or expired code")
		return
	}

	// The secret is never checked, but the code must go back to the client it
	// was issued to.
	clientID := r.PostForm.Get("client_id")
	if basicID, _, ok := r.BasicAuth(); ok {
		if unescaped, err := url.QueryUnescape(basicID); err == nil {
			basicID = unescaped
		}
		clientID = basicID
	}
	if clientID != g.clientID {
		tokenError(w, "invalid_grant", "code was issued to a different client")
		return
	}
	if r.PostForm.Get("redirect_uri") != g.redirectURI {
		tokenError(w, "invalid_grant", "redirect_uri does not match the authorization request")
		return
	}
	if g.codeChallenge != "" && !verifyPKCE(g.codeChallenge, r.PostForm.Get("code_verifier")) {
		tokenError(w, "invalid_grant", "code_verifier does not match code_challenge")
		return
	}

	idToken, err := s.signIDToken(g)
	if err != nil {
		http.Error(w, "failed to sign id token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": randomString(24),
		"token_type":   "Bearer",
		"expires_in":   int(tokenTTL.Seconds()),
		"id_token":     idToken,
	})
}

func (s *Server) signIDToken(g grant) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": s.issuer,
		"sub": g.user.Sub,
		"aud": g.clientID,
		"iat": now.Unix(),
		"exp": now.Add(tokenTTL).Unix(),
	}
	if g.nonce != "" {
		claims["nonce"] = g.nonce
	}
	if g.user.Nickname != "" {
		claims["nickname"] = g.user.Nickname
	}
	if g.user.Picture != "" {
		claims["picture"] = g.user.Picture
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = s.keyID
	return token.SignedString(s.key)
}

// challengeFor returns the PKCE challenge in a form verifyPKCE can compare:
// "S256:<challenge>" or "plain:<challenge>", or "" when PKCE is not in use.
func challengeFor(q url.Values) string {
	challenge := q.Get("code_challenge")
	if challenge == "" {
		return ""
	}
	method := q.Get("code_challenge_method")
	if method == "" {
		method = "plain"
	}
	return method + ":" + challenge
}

func verifyPKCE(stored, verifier string) bool {
	method, challenge, _ := strings.Cut(stored, ":")
	switch method {
	case "S256":
		sum := sha256.Sum256([]byte(verifier))
		return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
	case "plain":
		return verifier == challenge
	default:
		return false
	}
}

func tokenError(w http.ResponseWriter, code, description string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{
		"error":             code,
		"error_description": description,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}

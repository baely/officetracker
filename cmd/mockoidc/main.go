// Command mockoidc runs a mock OpenID Connect provider for local development.
// It signs users in without asking for credentials; see internal/mockoidc.
//
// Configuration (all optional):
//
//	MOCK_OIDC_ADDR    listen address, default ":4011"
//	MOCK_OIDC_ISSUER  URL the provider is reached on, default "http://localhost:4011"
//	MOCK_OIDC_USERS   JSON array of {"sub", "nickname", "picture"}. One user
//	                  signs in instantly; several show a one-click picker.
package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/baely/officetracker/internal/mockoidc"
)

func main() {
	addr := envOr("MOCK_OIDC_ADDR", ":4011")
	issuer := envOr("MOCK_OIDC_ISSUER", "http://localhost:4011")

	users, err := mockoidc.ParseUsers(os.Getenv("MOCK_OIDC_USERS"))
	if err != nil {
		slog.Error("invalid MOCK_OIDC_USERS", "error", err)
		os.Exit(1)
	}

	srv, err := mockoidc.New(issuer, users)
	if err != nil {
		slog.Error("failed to start mock oidc provider", "error", err)
		os.Exit(1)
	}

	slog.Info("mock oidc provider listening", "addr", addr, "issuer", issuer, "users", len(users))
	if err := http.ListenAndServe(addr, srv); err != nil {
		slog.Error("mock oidc provider stopped", "error", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

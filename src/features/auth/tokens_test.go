package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/contre95/stella/src/features/auth"
	"github.com/contre95/stella/src/features/config"
	"github.com/contre95/stella/src/infra/database"
)

func newService(t *testing.T) *auth.Service {
	t.Helper()
	dir := t.TempDir()
	db, err := database.NewSqliteSRS(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg, err := config.NewManager(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := auth.NewService(context.Background(), db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestAPITokenLifecycle(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)
	raw, err := svc.CreateAPIToken(ctx, auth.LocalUserID, auth.TokenRequest{
		Name: "claude", Scopes: []string{"decks:read"}, Expires: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "stella_") {
		t.Fatalf("token %q lacks prefix", raw)
	}
	_, scopes, err := svc.Authenticate(ctx, raw)
	if err != nil || scopes.String() != "decks:read" {
		t.Fatalf("authenticate: scopes %q, err %v", scopes, err)
	}
	tokens, err := svc.ListAPITokens(ctx, auth.LocalUserID)
	if err != nil || len(tokens) != 1 || tokens[0].LastUsed == 0 {
		t.Fatalf("list: %+v, err %v", tokens, err)
	}
	id := tokens[0].ID

	update := auth.TokenRequest{Scopes: []string{"cards:read"}}
	if err := svc.UpdateAPIToken(ctx, "someone-else", id, update); !errors.Is(err, auth.ErrInvalidAPIToken) {
		t.Fatalf("update by another user: %v", err)
	}
	if err := svc.UpdateAPIToken(ctx, auth.LocalUserID, id, update); err != nil {
		t.Fatal(err)
	}
	if _, scopes, _ = svc.Authenticate(ctx, raw); scopes.String() != "cards:read" {
		t.Fatalf("scopes after update: %q", scopes)
	}

	if err := svc.RevokeAPIToken(ctx, id, auth.LocalUserID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Authenticate(ctx, raw); !errors.Is(err, auth.ErrInvalidAPIToken) {
		t.Fatalf("revoked token: %v", err)
	}
}

func TestCreateAPITokenRejectsBadRequests(t *testing.T) {
	svc := newService(t)
	for name, req := range map[string]auth.TokenRequest{
		"no name":       {Scopes: []string{"cards:read"}},
		"no scopes":     {Name: "x"},
		"unknown scope": {Name: "x", Scopes: []string{"cards:read", "admin"}},
		"past expiry":   {Name: "x", Scopes: []string{"cards:read"}, Expires: time.Now().Add(-time.Hour)},
	} {
		var errs auth.TokenErrors
		if _, err := svc.CreateAPIToken(context.Background(), auth.LocalUserID, req); !errors.As(err, &errs) {
			t.Errorf("%s: err = %v, want TokenErrors", name, err)
		}
	}
}

func TestMCPRequiresTokenInSingleUserMode(t *testing.T) {
	svc := newService(t)
	handler := svc.MCPBearerMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("request reached the handler")
	}))
	for _, header := range []string{"", "Bearer nope", "Bearer stella_nope"} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%q: status %d", header, rec.Code)
		}
	}
}

package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

type mcpIdentityKey struct{}

type mcpIdentity struct {
	userID string
	scopes Scopes
}

// MCPIdentityFromContext returns the user ID and scopes injected by
// MCPBearerMiddleware, or zero values if the middleware was not run.
func MCPIdentityFromContext(ctx context.Context) (string, Scopes) {
	id, _ := ctx.Value(mcpIdentityKey{}).(mcpIdentity)
	return id.userID, id.scopes
}

// MCPBearerMiddleware is a net/http middleware that authenticates requests to
// the MCP endpoint with an API token (/settings/tokens), in both single- and
// multi-user mode.
func (s *Service) MCPBearerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
			mcpUnauthorized(w, "missing bearer token")
			return
		}
		user, scopes, err := s.Authenticate(r.Context(), parts[1])
		switch {
		case errors.Is(err, ErrInvalidAPIToken):
			mcpUnauthorized(w, "invalid or expired token")
			return
		case err != nil:
			slog.Error("mcp authentication failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		ctx := context.WithValue(r.Context(), mcpIdentityKey{}, mcpIdentity{userID: user.ID, scopes: scopes})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func mcpUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="stella"`)
	http.Error(w, msg, http.StatusUnauthorized)
}

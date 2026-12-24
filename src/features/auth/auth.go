// Package auth owns users, login sessions, the OIDC login flow, and the
// scoped API tokens that MCP clients and sync devices authenticate with. When
// auth.enabled is false (single-user mode) there is no login: the web UI is
// pinned to the built-in local user. API tokens are required in both modes.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/contre95/stella/src/features/config"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// LocalUserID is the fixed ID of the built-in account that owns all data in
// single-user mode.
const LocalUserID = "local"

// ErrNoSession is returned by Store.UserBySession for unknown or expired
// session tokens.
var ErrNoSession = errors.New("no session")

// ErrInvalidAPIToken is returned when an API token is unknown or expired.
var ErrInvalidAPIToken = errors.New("invalid api token")

// User is an account that owns decks, groups, facts, cards, and reviews.
type User struct {
	ID      string
	Issuer  string // OIDC issuer URL, or "local" for the single-user account
	Subject string // OIDC subject claim; unique per issuer
	Email   string
	Name    string
	Created int64 // POSIX seconds
}

// DisplayName is the best human label available for the user.
func (u *User) DisplayName() string {
	switch {
	case u.Name != "":
		return u.Name
	case u.Email != "":
		return u.Email
	default:
		return u.Subject
	}
}

// Store is the persistence contract for users, sessions, and API tokens.
type Store interface {
	// UpsertUser returns the user with u's (issuer, subject) identity, creating
	// it with u's ID if missing and refreshing name/email if they changed.
	UpsertUser(ctx context.Context, u *User) (*User, error)
	AddSession(ctx context.Context, tokenHash, userID string, expires int64) error
	// UserBySession resolves an unexpired session token hash to its user;
	// ErrNoSession when the session is unknown or expired.
	UserBySession(ctx context.Context, tokenHash string, now int64) (*User, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteExpiredSessions(ctx context.Context, now int64) error
	AddAPIToken(ctx context.Context, t *APIToken) error
	// UseAPIToken resolves an unexpired token hash to its owner and record,
	// stamping the token's last use with now; ErrInvalidAPIToken when the
	// token is unknown or expired.
	UseAPIToken(ctx context.Context, tokenHash string, now int64) (*User, *APIToken, error)
	// UpdateAPIToken changes the scopes and expiry of the token t.ID, only if
	// it belongs to t.UserID; ErrInvalidAPIToken otherwise.
	UpdateAPIToken(ctx context.Context, t *APIToken) error
	// DeleteAPIToken deletes the token only if it belongs to userID, so one
	// user can never revoke another's token.
	DeleteAPIToken(ctx context.Context, id, userID string) error
	ListAPITokens(ctx context.Context, userID string) ([]*APIToken, error)
}

// Service drives authentication: the OIDC login flow, session cookies, and
// the request middleware. In single-user mode only the middleware is active.
type Service struct {
	store      Store
	cfg        *config.Manager
	publicURLs []string // normalized (no trailing slash); [0] is the fallback for an unrecognized Host
	endpoint   oauth2.Endpoint
	verifiers  map[string]*oidc.IDTokenVerifier // keyed by the matching entry in publicURLs
}

// NewService builds the auth service. Single-user mode just ensures the local
// account exists; multi-user mode also runs OIDC discovery against the
// configured issuer, so the identity provider must be reachable at startup.
func NewService(ctx context.Context, store Store, cfg *config.Manager) (*Service, error) {
	s := &Service{store: store, cfg: cfg}
	a := cfg.Get().Auth
	if !a.Enabled {
		_, err := store.UpsertUser(ctx, &User{
			ID: LocalUserID, Issuer: "local", Subject: "local", Created: time.Now().Unix(),
		})
		if err != nil {
			return nil, fmt.Errorf("ensuring local user: %w", err)
		}
		return s, nil
	}
	for _, u := range a.PublicURLs {
		s.publicURLs = append(s.publicURLs, strings.TrimRight(u, "/"))
	}
	provider, err := oidc.NewProvider(ctx, a.OIDC.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery for %q: %w", a.OIDC.Issuer, err)
	}
	s.endpoint = provider.Endpoint()
	// CIMD clients are public by definition (token_endpoint_auth_method:
	// none) — the client_id is the URL of the metadata document Stella
	// serves itself (see clientMetadata in handlers.go), not a
	// provider-issued string, and there is no secret. Under CIMD, each
	// configured public URL is a distinct client identity to the provider
	// (its client_id is that URL's own metadata document), so each needs its
	// own verifier checking the ID token audience against it.
	s.verifiers = make(map[string]*oidc.IDTokenVerifier, len(s.publicURLs))
	for _, publicURL := range s.publicURLs {
		clientID := a.OIDC.ClientID
		if a.OIDC.CIMD {
			clientID = clientMetadataURL(publicURL)
		}
		s.verifiers[publicURL] = provider.Verifier(&oidc.Config{ClientID: clientID})
	}
	return s, nil
}

// SingleUser reports whether authentication is disabled (auth.enabled: false).
func (s *Service) SingleUser() bool { return !s.cfg.Get().Auth.Enabled }

// oauthConfig builds the oauth2.Config for logging a browser in against the
// upstream OIDC provider, scoped to publicURL: the client_id (in CIMD mode)
// and redirect_uri both depend on which of Auth.PublicURLs the request came
// in on.
func (s *Service) oauthConfig(publicURL string) *oauth2.Config {
	a := s.cfg.Get().Auth
	clientID, clientSecret := a.OIDC.ClientID, a.OIDC.ClientSecret
	if a.OIDC.CIMD {
		clientID, clientSecret = clientMetadataURL(publicURL), ""
	}
	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     s.endpoint,
		RedirectURL:  publicURL + "/auth/callback",
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}
}

// secureCookies reports whether cookies should carry the Secure flag, derived
// from publicURL — the request's resolved base URL — being served over https.
func (s *Service) secureCookies(publicURL string) bool {
	return strings.HasPrefix(publicURL, "https://")
}

// effectivePublicURL returns the configured Auth.PublicURLs entry whose host
// matches host (as sent in the request's Host header), so the login flow
// mirrors whichever domain the instance was actually reached at. Falls back to the first configured entry
// for a Host that matches none of them — e.g. a request via a raw IP.
func (s *Service) effectivePublicURL(host string) string {
	for _, u := range s.publicURLs {
		if pu, err := url.Parse(u); err == nil && pu.Host == host {
			return u
		}
	}
	if len(s.publicURLs) > 0 {
		return s.publicURLs[0]
	}
	return ""
}

// randomToken returns a fresh 256-bit URL-safe random string.
func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failing is unrecoverable
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken maps a session or API token to the digest stored in the database,
// so a leaked database does not leak usable credentials.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

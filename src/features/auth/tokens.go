package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Scope is one permission an API token can carry. No scope implies another.
type Scope string

const (
	ScopeCardsRead   Scope = "cards:read"
	ScopeCardsWrite  Scope = "cards:write"
	ScopeCardsDelete Scope = "cards:delete"
	ScopeDecksRead   Scope = "decks:read"
	ScopeDecksWrite  Scope = "decks:write"
	ScopeDecksDelete Scope = "decks:delete"
	ScopeSync        Scope = "sync"
)

// ScopeInfo describes a scope to the person creating a token.
type ScopeInfo struct {
	Scope       Scope
	Description string
}

// scopeCatalog lists every scope, in the order they are shown and stored.
var scopeCatalog = []ScopeInfo{
	{ScopeCardsRead, "Read cards and their images"},
	{ScopeCardsWrite, "Create, edit and move cards, including adding or removing reverse cards"},
	{ScopeCardsDelete, "Delete cards"},
	{ScopeDecksRead, "Read decks, groups and tags"},
	{ScopeDecksWrite, "Create, rename and organise decks, groups and tags"},
	{ScopeDecksDelete, "Delete decks (with their cards), groups and tags"},
	{ScopeSync, "Sync a stella-x4 device: download decks and upload reviews"},
}

// ScopeCatalog returns every scope a token can be granted.
func ScopeCatalog() []ScopeInfo { return slices.Clone(scopeCatalog) }

// Scopes is the set of permissions granted to a token.
type Scopes []Scope

// AllScopes returns every scope in the catalog.
func AllScopes() Scopes {
	all := make(Scopes, len(scopeCatalog))
	for i, info := range scopeCatalog {
		all[i] = info.Scope
	}
	return all
}

// ParseScopes reads the space-separated form produced by Scopes.String.
// Unknown names are dropped.
func ParseScopes(s string) Scopes {
	names := strings.Fields(s)
	var scopes Scopes
	for _, scope := range AllScopes() {
		if slices.Contains(names, string(scope)) {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

// Has reports whether the set includes scope.
func (s Scopes) Has(scope Scope) bool { return slices.Contains(s, scope) }

// String returns the space-separated form of the set.
func (s Scopes) String() string {
	names := make([]string, len(s))
	for i, scope := range s {
		names[i] = string(scope)
	}
	return strings.Join(names, " ")
}

const (
	// tokenPrefix marks a string as a Stella API token.
	tokenPrefix = "stella_"
	// maxTokenNameLength caps the label a user gives a token.
	maxTokenNameLength = 100
)

// APIToken is a long-lived, scoped credential for MCP clients and sync
// devices. Only its hash is stored.
type APIToken struct {
	ID       string
	UserID   string
	Name     string
	Hash     string // SHA-256 hex of the raw token (never store raw)
	Suffix   string // last characters of the raw token, to tell tokens apart
	Scopes   Scopes
	Created  int64 // POSIX seconds
	Expires  int64 // POSIX seconds; 0 = never
	LastUsed int64 // POSIX seconds; 0 = never
}

// MaskedToken is the displayable stand-in for the raw token.
func (t *APIToken) MaskedToken() string { return tokenPrefix + "…" + t.Suffix }

// TokenRequest is what a user chooses when creating or editing a token.
type TokenRequest struct {
	Name    string // used on create only
	Scopes  []string
	Expires time.Time // zero = never
}

// TokenErrors maps a TokenRequest field to what is wrong with it.
type TokenErrors map[string]string

func (TokenErrors) Error() string { return "invalid token request" }

// validateGrant checks the parts of a request that can be both set and edited.
func validateGrant(req TokenRequest, now time.Time, errs TokenErrors) Scopes {
	scopes := ParseScopes(strings.Join(req.Scopes, " "))
	if len(scopes) == 0 || len(scopes) != len(req.Scopes) {
		errs["scopes"] = "Select at least one valid permission"
	}
	if !req.Expires.IsZero() && !req.Expires.After(now) {
		errs["expires"] = "The expiry date must be in the future"
	}
	return scopes
}

func unixOrNever(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// CreateAPIToken mints a token for the user. The raw token is returned once —
// only its hash is persisted. An invalid request returns TokenErrors.
func (s *Service) CreateAPIToken(ctx context.Context, userID string, req TokenRequest) (string, error) {
	now := time.Now()
	errs := TokenErrors{}
	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		errs["name"] = "Name is required"
	case len([]rune(name)) > maxTokenNameLength:
		errs["name"] = "Name must be at most 100 characters"
	}
	scopes := validateGrant(req, now, errs)
	if len(errs) > 0 {
		return "", errs
	}

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	raw := tokenPrefix + hex.EncodeToString(secret)
	return raw, s.store.AddAPIToken(ctx, &APIToken{
		ID:      uuid.NewString(),
		UserID:  userID,
		Name:    name,
		Hash:    hashToken(raw),
		Suffix:  raw[len(raw)-4:],
		Scopes:  scopes,
		Created: now.Unix(),
		Expires: unixOrNever(req.Expires),
	})
}

// UpdateAPIToken changes what an existing token may do and until when. The
// secret itself stays the same.
func (s *Service) UpdateAPIToken(ctx context.Context, userID, id string, req TokenRequest) error {
	errs := TokenErrors{}
	scopes := validateGrant(req, time.Now(), errs)
	if len(errs) > 0 {
		return errs
	}
	return s.store.UpdateAPIToken(ctx, &APIToken{
		ID: id, UserID: userID, Scopes: scopes, Expires: unixOrNever(req.Expires),
	})
}

// ListAPITokens returns all API tokens for the user.
func (s *Service) ListAPITokens(ctx context.Context, userID string) ([]*APIToken, error) {
	return s.store.ListAPITokens(ctx, userID)
}

// RevokeAPIToken deletes an API token, scoped to its owner so a user can never
// revoke another user's token.
func (s *Service) RevokeAPIToken(ctx context.Context, id, userID string) error {
	return s.store.DeleteAPIToken(ctx, id, userID)
}

// Authenticate resolves a raw API token to its owner and granted scopes;
// ErrInvalidAPIToken when it is unknown or expired.
func (s *Service) Authenticate(ctx context.Context, raw string) (*User, Scopes, error) {
	if !strings.HasPrefix(raw, tokenPrefix) {
		return nil, nil, ErrInvalidAPIToken
	}
	user, token, err := s.store.UseAPIToken(ctx, hashToken(raw), time.Now().Unix())
	if err != nil {
		return nil, nil, err
	}
	return user, token.Scopes, nil
}

package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/contre95/stella/src/features/auth"
)

func (s *SqliteSRS) AddAPIToken(ctx context.Context, t *auth.APIToken) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, user_id, name, token_hash, suffix, scopes, created, expires)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, t.Hash, t.Suffix, t.Scopes.String(), t.Created, t.Expires)
	return err
}

func (s *SqliteSRS) UseAPIToken(ctx context.Context, tokenHash string, now int64) (*auth.User, *auth.APIToken, error) {
	var u auth.User
	var t auth.APIToken
	var scopes string
	err := s.db.QueryRowContext(ctx,
		`SELECT u.id, u.issuer, u.subject, u.email, u.name, u.created, t.id, t.scopes
		 FROM api_tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.token_hash=? AND (t.expires=0 OR t.expires>?)`, tokenHash, now).
		Scan(&u.ID, &u.Issuer, &u.Subject, &u.Email, &u.Name, &u.Created, &t.ID, &scopes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, auth.ErrInvalidAPIToken
	}
	if err != nil {
		return nil, nil, err
	}
	t.UserID, t.Scopes, t.LastUsed = u.ID, auth.ParseScopes(scopes), now
	if _, err := s.db.ExecContext(ctx, `UPDATE api_tokens SET last_used=? WHERE id=?`, now, t.ID); err != nil {
		return nil, nil, err
	}
	return &u, &t, nil
}

func (s *SqliteSRS) UpdateAPIToken(ctx context.Context, t *auth.APIToken) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE api_tokens SET scopes=?, expires=? WHERE id=? AND user_id=?`,
		t.Scopes.String(), t.Expires, t.ID, t.UserID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return auth.ErrInvalidAPIToken
	}
	return nil
}

func (s *SqliteSRS) DeleteAPIToken(ctx context.Context, id, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM api_tokens WHERE id=? AND user_id=?`, id, userID)
	return err
}

func (s *SqliteSRS) ListAPITokens(ctx context.Context, userID string) ([]*auth.APIToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, name, suffix, scopes, created, expires, last_used
		 FROM api_tokens WHERE user_id=? ORDER BY created DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tokens []*auth.APIToken
	for rows.Next() {
		t := &auth.APIToken{}
		var scopes string
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.Suffix, &scopes, &t.Created, &t.Expires, &t.LastUsed); err != nil {
			return nil, err
		}
		t.Scopes = auth.ParseScopes(scopes)
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

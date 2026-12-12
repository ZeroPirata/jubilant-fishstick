// Package apitokens guarda os tokens pessoais de API (só o hash) e autentica quem
// chega com um deles.
package apitokens

import (
	"context"
	"errors"
	"hackton-treino/internal/apitoken"
	"hackton-treino/internal/db"
	"hackton-treino/internal/security"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// MaxActivePerUser limita quantos tokens ativos cada usuário pode ter.
const MaxActivePerUser = 10

var (
	ErrInvalidToken = errors.New("token de API inválido, vencido ou revogado")
	ErrInvalidUser  = errors.New("usuário inválido")
)

// Token é o que a lista mostra: nunca o token nem o hash.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scope      string     `json:"scope"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Active     bool       `json:"active"`
}

type Repository struct {
	q   *db.Queries
	now func() time.Time
}

func New(conn db.DBTX) *Repository {
	return &Repository{q: db.New(conn), now: time.Now}
}

// Create gera um token novo e devolve o texto dele (a única vez que ele aparece).
func (r *Repository) Create(ctx context.Context, userID, name string, expiresAt *time.Time) (Token, string, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return Token{}, "", err
	}
	plain, display, hash, err := apitoken.Generate()
	if err != nil {
		return Token{}, "", err
	}
	row, err := r.q.QueryInsertApiToken(ctx, db.QueryInsertApiTokenParams{
		UserID:      uid,
		Name:        name,
		TokenPrefix: display,
		TokenHash:   hash,
		ExpiresAt:   tsFromPtr(expiresAt),
	})
	if err != nil {
		return Token{}, "", err
	}
	return r.view(row.ID, row.Name, row.TokenPrefix, row.Scope, row.CreatedAt, row.ExpiresAt, row.LastUsedAt, row.RevokedAt), plain, nil
}

func (r *Repository) List(ctx context.Context, userID string) ([]Token, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.QueryListApiTokens(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]Token, 0, len(rows))
	for _, x := range rows {
		out = append(out, r.view(x.ID, x.Name, x.TokenPrefix, x.Scope, x.CreatedAt, x.ExpiresAt, x.LastUsedAt, x.RevokedAt))
	}
	return out, nil
}

func (r *Repository) CountActive(ctx context.Context, userID string) (int, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}
	n, err := r.q.QueryCountActiveApiTokens(ctx, uid)
	return int(n), err
}

// Revoke revoga um token do usuário. false: não existe, é de outro usuário ou já
// estava revogado.
func (r *Repository) Revoke(ctx context.Context, userID, tokenID string) (bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return false, err
	}
	tid, err := parseUUID(tokenID)
	if err != nil {
		return false, nil
	}
	n, err := r.q.QueryRevokeApiToken(ctx, db.QueryRevokeApiTokenParams{ID: tid, UserID: uid})
	return n > 0, err
}

// Authenticate implementa middleware.APITokenAuthenticator.
func (r *Repository) Authenticate(ctx context.Context, token string) (security.ValidatedClaims, error) {
	if !apitoken.IsAPIToken(token) {
		return security.ValidatedClaims{}, ErrInvalidToken
	}
	row, err := r.q.QueryAuthenticateApiToken(ctx, apitoken.Hash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return security.ValidatedClaims{}, ErrInvalidToken
	}
	if err != nil {
		return security.ValidatedClaims{}, err
	}
	c := security.ValidatedClaims{
		UserID: row.UserID.String(),
		JTI:    "api-token:" + row.ID.String(),
		Scope:  row.Scope,
	}
	if row.ExpiresAt.Valid {
		c.Exp = row.ExpiresAt.Time
	}
	return c, nil
}

func (r *Repository) view(id pgtype.UUID, name, prefix, scope string, created, expires, lastUsed, revoked pgtype.Timestamptz) Token {
	t := Token{
		ID:         id.String(),
		Name:       name,
		Prefix:     prefix,
		Scope:      scope,
		CreatedAt:  created.Time,
		ExpiresAt:  ptrFromTs(expires),
		LastUsedAt: ptrFromTs(lastUsed),
		RevokedAt:  ptrFromTs(revoked),
	}
	t.Active = t.RevokedAt == nil && (t.ExpiresAt == nil || t.ExpiresAt.After(r.now()))
	return t
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil || !u.Valid {
		return pgtype.UUID{}, ErrInvalidUser
	}
	return u, nil
}

func tsFromPtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func ptrFromTs(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time
	return &t
}

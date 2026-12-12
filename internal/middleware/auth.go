package middleware

import (
	"context"
	"hackton-treino/internal/apitoken"
	"hackton-treino/internal/security"
	"hackton-treino/internal/util"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

type contextKey string

const (
	ContextKeyUserID contextKey = "userID"
)

func GetUserID(ctx context.Context) (pgtype.UUID, bool) {
	claims, ok := ctx.Value(ContextKeyUserID).(security.ValidatedClaims)
	if !ok {
		return pgtype.UUID{}, false
	}
	pgUuid, err := util.ParseUUID(claims.UserID)
	if err != nil {
		return pgtype.UUID{}, false
	}
	return pgUuid, true
}

func GetAuthClaims(ctx context.Context) (security.ValidatedClaims, bool) {
	claims, ok := ctx.Value(ContextKeyUserID).(security.ValidatedClaims)
	return claims, ok
}

// APITokenAuthenticator confere um token pessoal de API (jp_...) no banco.
type APITokenAuthenticator interface {
	Authenticate(ctx context.Context, token string) (security.ValidatedClaims, error)
}

// AuthMiddleware aceita só a sessão do site (JWT).
func AuthMiddleware(provider security.TokenProvider) func(next http.Handler) http.Handler {
	return AuthWithAPITokens(provider, nil)
}

// AuthWithAPITokens aceita a sessão do site (JWT) e, se apiTokens não for nil, também
// o token pessoal de API (jp_...). O token pessoal só vale no cabeçalho Authorization:
// na URL ele acabaria em logs e no histórico do navegador. Quem chega com ele tem o
// escopo do token nas claims; APITokenScopeMiddleware é quem limita o acesso.
func AuthWithAPITokens(provider security.TokenProvider, apiTokens APITokenAuthenticator) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var tokenString string
			fromHeader := false

			if h := r.Header.Get("Authorization"); h != "" {
				parts := strings.Split(h, " ")
				if len(parts) == 2 && parts[0] == "Bearer" {
					tokenString = parts[1]
					fromHeader = true
				}
			}
			// Fallback para query param — usado pelo EventSource (SSE) que não suporta headers
			if tokenString == "" {
				tokenString = r.URL.Query().Get("token")
			}
			if tokenString == "" {
				http.Error(w, "missing Authorization header", http.StatusUnauthorized)
				return
			}

			var (
				claims security.ValidatedClaims
				err    error
			)
			if strings.HasPrefix(tokenString, apitoken.Prefix) {
				if apiTokens == nil {
					http.Error(w, "token de API não é aceito nesta rota", http.StatusUnauthorized)
					return
				}
				if !fromHeader {
					http.Error(w, "token de API só no cabeçalho Authorization", http.StatusUnauthorized)
					return
				}
				claims, err = apiTokens.Authenticate(r.Context(), tokenString)
			} else {
				claims, err = provider.Validate(tokenString)
				claims.Scope = "" // JWT da sessão: acesso do próprio usuário
			}
			if err != nil {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), ContextKeyUserID, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// APITokenScopeMiddleware limita o que um token pessoal pode fazer (deve vir depois
// do AuthWithAPITokens). A sessão do site passa direto. O caminho conferido é o que
// chega aqui, já sem o /api/v1.
func APITokenScopeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := GetAuthClaims(r.Context())
		if !ok || claims.Scope == "" {
			next.ServeHTTP(w, r)
			return
		}
		if claims.Scope != apitoken.ScopeRead || !apitoken.ReadOnlyAllowed(r.Method, r.URL.Path) {
			http.Error(w, "token de API só de leitura: rota ou método não permitido", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

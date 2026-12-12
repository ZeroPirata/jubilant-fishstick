package middleware

import (
	"context"
	"errors"
	"hackton-treino/internal/apitoken"
	"hackton-treino/internal/security"
	"net/http"
	"net/http/httptest"
	"testing"
)

// apiTokenStub simula o banco de tokens: aceita só `valid`.
type apiTokenStub struct {
	valid  string
	claims security.ValidatedClaims
	calls  int
}

func (s *apiTokenStub) Authenticate(_ context.Context, token string) (security.ValidatedClaims, error) {
	s.calls++
	if token != s.valid {
		return security.ValidatedClaims{}, errors.New("inválido")
	}
	return s.claims, nil
}

func newAPIStub(t *testing.T) (*apiTokenStub, string) {
	t.Helper()
	tok, _, _, err := apitoken.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return &apiTokenStub{valid: tok, claims: security.ValidatedClaims{
		UserID: "550e8400-e29b-41d4-a716-446655440000", JTI: "api-token:1", Scope: apitoken.ScopeRead,
	}}, tok
}

// chain monta a mesma ordem do routes.Setup: auth → escopo → handler.
func chain(provider security.TokenProvider, api APITokenAuthenticator, seen *security.ValidatedClaims) http.Handler {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen, _ = GetAuthClaims(r.Context())
		}
		w.WriteHeader(http.StatusOK)
	})
	return AuthWithAPITokens(provider, api)(APITokenScopeMiddleware(h))
}

func do(h http.Handler, method, target, auth string) int {
	req := httptest.NewRequest(method, target, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestAPIToken_LeituraLiberada(t *testing.T) {
	api, tok := newAPIStub(t)
	jwt := &tokenProviderStub{returnErr: errors.New("não deveria chamar o JWT")}
	var seen security.ValidatedClaims
	h := chain(jwt, api, &seen)

	for _, p := range []string{"/jobs", "/jobs/1", "/discovery/jobs", "/discovery/jobs/1", "/applications", "/auto-select/runs/1"} {
		if code := do(h, "GET", p, "Bearer "+tok); code != http.StatusOK {
			t.Errorf("GET %s com token de leitura = %d, quer 200", p, code)
		}
	}
	if seen.UserID != api.claims.UserID || seen.Scope != apitoken.ScopeRead {
		t.Errorf("claims no contexto = %+v", seen)
	}
}

func TestAPIToken_EscritaEOutrasRotasBloqueadas(t *testing.T) {
	api, tok := newAPIStub(t)
	h := chain(&tokenProviderStub{}, api, nil)

	cases := []struct{ method, path string }{
		{"POST", "/jobs"},
		{"DELETE", "/jobs/1"},
		{"PUT", "/jobs/1"},
		{"POST", "/discovery/refresh"},
		{"POST", "/auto-select/runs"},
		{"GET", "/users/me"},
		{"GET", "/users/me/api-tokens"},
		{"POST", "/users/me/api-tokens"},
		{"GET", "/admin/users"},
		{"GET", "/security/events"},
		{"POST", "/auth/logout"},
		{"GET", "/jobs/../admin/users"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/", nil)
		req.URL.Path = c.path // sem limpar: o middleware tem que recusar o caminho sujo
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s com token de leitura = %d, quer 403", c.method, c.path, rec.Code)
		}
	}
}

func TestAPIToken_NaURLRecusado(t *testing.T) {
	api, tok := newAPIStub(t)
	h := chain(&tokenProviderStub{}, api, nil)
	if code := do(h, "GET", "/jobs?token="+tok, ""); code != http.StatusUnauthorized {
		t.Errorf("token de API em ?token= = %d, quer 401", code)
	}
	if api.calls != 0 {
		t.Error("token na URL não deve nem ser consultado no banco")
	}
}

func TestAPIToken_InvalidoOuRevogado(t *testing.T) {
	api, _ := newAPIStub(t)
	outro, _, _, _ := apitoken.Generate()
	h := chain(&tokenProviderStub{}, api, nil)
	if code := do(h, "GET", "/jobs", "Bearer "+outro); code != http.StatusUnauthorized {
		t.Errorf("token desconhecido = %d, quer 401", code)
	}
}

func TestAPIToken_RotaSemSuporte(t *testing.T) {
	// AuthMiddleware (sem autenticador de API: SSE, downloads) recusa jp_ sem ir ao JWT.
	_, tok := newAPIStub(t)
	jwt := &tokenProviderStub{returnClaims: security.ValidatedClaims{UserID: "x"}}
	h := AuthMiddleware(jwt)(okHandler)
	if code := do(h, "GET", "/jobs/events", "Bearer "+tok); code != http.StatusUnauthorized {
		t.Errorf("jp_ em rota só de sessão = %d, quer 401", code)
	}
}

func TestAPIToken_SessaoDoSiteNaoMuda(t *testing.T) {
	// JWT continua com acesso total, mesmo se o provider devolvesse um escopo.
	api, _ := newAPIStub(t)
	jwt := &tokenProviderStub{returnClaims: security.ValidatedClaims{UserID: "u1", Scope: apitoken.ScopeRead}}
	var seen security.ValidatedClaims
	h := chain(jwt, api, &seen)

	for _, c := range []struct{ method, path string }{{"POST", "/jobs"}, {"GET", "/users/me"}, {"GET", "/admin/users"}} {
		if code := do(h, c.method, c.path, "Bearer eyJ.jwt.sig"); code != http.StatusOK {
			t.Errorf("JWT %s %s = %d, quer 200", c.method, c.path, code)
		}
	}
	if seen.Scope != "" {
		t.Errorf("JWT não pode carregar escopo de token de API: %q", seen.Scope)
	}
	if code := do(h, "GET", "/jobs?token=eyJ.jwt.sig", ""); code != http.StatusOK {
		t.Errorf("JWT em ?token= (SSE/download) deve continuar valendo, veio %d", code)
	}
	if api.calls != 0 {
		t.Error("JWT não deve consultar a tabela de tokens")
	}
}

func TestAPITokenScope_EscopoDesconhecidoBloqueia(t *testing.T) {
	h := APITokenScopeMiddleware(okHandler)
	req := httptest.NewRequest("GET", "/jobs", nil)
	req = req.WithContext(context.WithValue(req.Context(), ContextKeyUserID, security.ValidatedClaims{UserID: "u", Scope: "write"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("escopo desconhecido = %d, quer 403", rec.Code)
	}
}

func TestAPIToken_PerfilDeCarreira(t *testing.T) {
	api, tok := newAPIStub(t)
	h := chain(&tokenProviderStub{}, api, nil)
	if code := do(h, "GET", "/users/me/career", "Bearer "+tok); code != http.StatusOK {
		t.Errorf("GET /users/me/career com token de leitura = %d, quer 200", code)
	}
	for _, c := range []struct{ method, path string }{
		{"PUT", "/users/me/career"}, {"POST", "/users/me/career"}, {"DELETE", "/users/me/career"},
		{"GET", "/users/me"}, {"PUT", "/users/me/profile"}, {"GET", "/users/me/links"},
		{"GET", "/users/me/experiences"}, {"POST", "/users/me/experiences"}, {"DELETE", "/users/me/skills/1"},
		{"POST", "/jobs"}, {"DELETE", "/jobs/1"},
	} {
		if code := do(h, c.method, c.path, "Bearer "+tok); code != http.StatusForbidden {
			t.Errorf("%s %s com token de leitura = %d, quer 403", c.method, c.path, code)
		}
	}
}

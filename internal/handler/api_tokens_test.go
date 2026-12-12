package handler

import (
	"context"
	"encoding/json"
	"errors"
	"hackton-treino/internal/apitoken"
	"hackton-treino/internal/middleware"
	"hackton-treino/internal/repository/apitokens"
	"hackton-treino/internal/security"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

const tokUser = "550e8400-e29b-41d4-a716-446655440000"

type apiTokenStoreStub struct {
	active    int
	countErr  error
	created   []*time.Time
	names     []string
	revokeIDs []string
	revokeOK  bool
	list      []apitokens.Token
}

func (s *apiTokenStoreStub) Create(_ context.Context, userID, name string, exp *time.Time) (apitokens.Token, string, error) {
	s.created = append(s.created, exp)
	s.names = append(s.names, name)
	plain, display, _, _ := apitoken.Generate()
	return apitokens.Token{ID: "t1", Name: name, Prefix: display, Scope: "read", ExpiresAt: exp, Active: true}, plain, nil
}
func (s *apiTokenStoreStub) List(context.Context, string) ([]apitokens.Token, error) {
	return s.list, nil
}
func (s *apiTokenStoreStub) CountActive(context.Context, string) (int, error) {
	return s.active, s.countErr
}
func (s *apiTokenStoreStub) Revoke(_ context.Context, _, id string) (bool, error) {
	s.revokeIDs = append(s.revokeIDs, id)
	return s.revokeOK, nil
}

var fixedNow = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

func newTokHandler(s *apiTokenStoreStub) *APITokensHandler {
	h := NewAPITokensHandler(zap.NewNop(), s)
	h.Now = func() time.Time { return fixedNow }
	return h
}

func withClaims(r *http.Request, scope string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), middleware.ContextKeyUserID,
		security.ValidatedClaims{UserID: tokUser, JTI: "j", Scope: scope}))
}

func postToken(h *APITokensHandler, body, scope string) *httptest.ResponseRecorder {
	req := withClaims(httptest.NewRequest(http.MethodPost, "/users/me/api-tokens", strings.NewReader(body)), scope)
	rec := httptest.NewRecorder()
	h.Create(rec, req)
	return rec
}

func TestAPITokens_Create_DevolveTokenUmaVez(t *testing.T) {
	s := &apiTokenStoreStub{}
	rec := postToken(newTokHandler(s), `{"name":"  Claude Duet  "}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("resposta com o token precisa de Cache-Control: no-store")
	}
	var out struct {
		Data struct {
			Token, Prefix, Name string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !apitoken.IsAPIToken(out.Data.Token) || !strings.HasPrefix(out.Data.Token, out.Data.Prefix) {
		t.Fatalf("token/prefixo inesperados: %+v", out.Data)
	}
	if s.names[0] != "Claude Duet" {
		t.Errorf("nome deveria vir sem espaços nas pontas: %q", s.names[0])
	}
	if want := fixedNow.Add(90 * 24 * time.Hour); s.created[0] == nil || !s.created[0].Equal(want) {
		t.Errorf("validade padrão = %v, quer %v", s.created[0], want)
	}
}

func TestAPITokens_Create_Validade(t *testing.T) {
	cases := []struct {
		body     string
		wantCode int
		wantDays int // -1: nunca vence
	}{
		{`{"name":"a","expires_in_days":30}`, 201, 30},
		{`{"name":"a","expires_in_days":365}`, 201, 365},
		{`{"name":"a","expires_in_days":null}`, 201, -1},
		{`{"name":"a","expires_in_days":0}`, 400, 0},
		{`{"name":"a","expires_in_days":366}`, 400, 0},
		{`{"name":"a","expires_in_days":"30"}`, 400, 0},
		{`{"name":"a","expires_in_days":1.5}`, 400, 0},
	}
	for _, c := range cases {
		s := &apiTokenStoreStub{}
		rec := postToken(newTokHandler(s), c.body, "")
		if rec.Code != c.wantCode {
			t.Errorf("%s → %d, quer %d", c.body, rec.Code, c.wantCode)
			continue
		}
		if c.wantCode != 201 {
			if len(s.created) != 0 {
				t.Errorf("%s: não devia criar", c.body)
			}
			continue
		}
		got := s.created[0]
		if c.wantDays == -1 {
			if got != nil {
				t.Errorf("%s: devia não vencer, vence em %v", c.body, got)
			}
			continue
		}
		if want := fixedNow.Add(time.Duration(c.wantDays) * 24 * time.Hour); got == nil || !got.Equal(want) {
			t.Errorf("%s: vence em %v, quer %v", c.body, got, want)
		}
	}
}

func TestAPITokens_Create_Recusas(t *testing.T) {
	long := strings.Repeat("x", 61)
	cases := []struct {
		name, body string
		store      *apiTokenStoreStub
		scope      string
		want       int
	}{
		{"sem nome", `{"name":"  "}`, &apiTokenStoreStub{}, "", 400},
		{"nome longo", `{"name":"` + long + `"}`, &apiTokenStoreStub{}, "", 400},
		{"json inválido", `{`, &apiTokenStoreStub{}, "", 400},
		{"limite", `{"name":"a"}`, &apiTokenStoreStub{active: 10}, "", 409},
		{"erro no banco", `{"name":"a"}`, &apiTokenStoreStub{countErr: errors.New("x")}, "", 500},
		{"token de API cria token", `{"name":"a"}`, &apiTokenStoreStub{}, "read", 403},
	}
	for _, c := range cases {
		rec := postToken(newTokHandler(c.store), c.body, c.scope)
		if rec.Code != c.want {
			t.Errorf("%s: status = %d, quer %d", c.name, rec.Code, c.want)
		}
		if len(c.store.created) != 0 {
			t.Errorf("%s: não devia criar token", c.name)
		}
	}
}

func TestAPITokens_Create_SemUsuario(t *testing.T) {
	h := newTokHandler(&apiTokenStoreStub{})
	rec := httptest.NewRecorder()
	h.Create(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("sem sessão = %d, quer 401", rec.Code)
	}
}

func TestAPITokens_List(t *testing.T) {
	s := &apiTokenStoreStub{}
	h := newTokHandler(s)
	rec := httptest.NewRecorder()
	h.List(rec, withClaims(httptest.NewRequest(http.MethodGet, "/", nil), ""))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Errorf("lista vazia = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "hash") {
		t.Error("lista não pode expor hash")
	}

	rec = httptest.NewRecorder()
	h.List(rec, withClaims(httptest.NewRequest(http.MethodGet, "/", nil), "read"))
	if rec.Code != http.StatusForbidden {
		t.Errorf("token de API listando tokens = %d, quer 403", rec.Code)
	}
}

func TestAPITokens_Revoke(t *testing.T) {
	revoke := func(s *apiTokenStoreStub, scope string) int {
		req := withClaims(httptest.NewRequest(http.MethodDelete, "/users/me/api-tokens/abc", nil), scope)
		req.SetPathValue("id", "abc")
		rec := httptest.NewRecorder()
		newTokHandler(s).Revoke(rec, req)
		return rec.Code
	}
	if code := revoke(&apiTokenStoreStub{revokeOK: true}, ""); code != http.StatusNoContent {
		t.Errorf("revogar = %d, quer 204", code)
	}
	if code := revoke(&apiTokenStoreStub{revokeOK: false}, ""); code != http.StatusNotFound {
		t.Errorf("revogar inexistente = %d, quer 404", code)
	}
	s := &apiTokenStoreStub{revokeOK: true}
	if code := revoke(s, "read"); code != http.StatusForbidden || len(s.revokeIDs) != 0 {
		t.Errorf("token de API revogando = %d (chamadas %v), quer 403 sem chamar", code, s.revokeIDs)
	}
}

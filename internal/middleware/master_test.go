package middleware

import (
	"context"
	"hackton-treino/internal/repository/admin"
	"hackton-treino/internal/security"
	"net/http"
	"net/http/httptest"
	"testing"
)

// masterStub: só IsMaster/IsAdmin importam aqui.
type masterStub struct {
	admin.Repository
	masters map[string]bool
}

func (s masterStub) IsMaster(_ context.Context, id string) (bool, error) { return s.masters[id], nil }
func (s masterStub) IsAdmin(_ context.Context, id string) (bool, error)  { return true, nil }

// Remuneração atual (0.8.1): só o master passa; admin comum e usuário comum levam 403.
func TestMasterMiddleware_RemuneracaoSoMaster(t *testing.T) {
	const master = "11111111-1111-1111-1111-111111111111"
	const other = "22222222-2222-2222-2222-222222222222"
	h := MasterMiddleware(masterStub{masters: map[string]bool{master: true}})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, c := range []struct {
		user string
		want int
	}{{master, http.StatusOK}, {other, http.StatusForbidden}} {
		for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			req := httptest.NewRequest(m, "/users/me/compensation", nil)
			req = req.WithContext(context.WithValue(req.Context(), ContextKeyUserID, security.ValidatedClaims{UserID: c.user}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Errorf("%s %s: status %d, quer %d", c.user, m, rec.Code, c.want)
			}
		}
	}
	// Sem login: 401.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/me/compensation", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("sem login: %d", rec.Code)
	}
}

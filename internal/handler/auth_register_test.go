package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegister_CadastroFechado(t *testing.T) {
	// Fechado, responde 403 antes de ler o corpo ou tocar no banco (Users nil).
	h := &AuthHandler{RegistrationClosed: true}
	w := httptest.NewRecorder()
	h.Register(w, httptest.NewRequest(http.MethodPost, "/auth/register",
		strings.NewReader(`{"email":"a@b.com","password":"12345678"}`)))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, esperado 403", w.Code)
	}
}

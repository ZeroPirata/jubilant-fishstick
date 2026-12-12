package handler

import (
	"context"
	"encoding/json"
	"hackton-treino/internal/middleware"
	"hackton-treino/internal/repository/apitokens"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
)

// APITokenStore é o que o handler precisa do repositório (stub nos testes).
type APITokenStore interface {
	Create(ctx context.Context, userID, name string, expiresAt *time.Time) (apitokens.Token, string, error)
	List(ctx context.Context, userID string) ([]apitokens.Token, error)
	CountActive(ctx context.Context, userID string) (int, error)
	Revoke(ctx context.Context, userID, tokenID string) (bool, error)
}

const (
	apiTokenNameMax    = 60
	apiTokenMaxDays    = 365
	apiTokenDefaultDay = 90
)

// APITokensHandler cuida dos tokens pessoais de API (aba Perfil → Acesso por API).
// Só a sessão do site gerencia tokens: um token de API nunca cria nem revoga outro.
type APITokensHandler struct {
	*BaseHandler
	Store APITokenStore
	Now   func() time.Time
}

func NewAPITokensHandler(logger *zap.Logger, store APITokenStore) *APITokensHandler {
	return &APITokensHandler{BaseHandler: NewBaseHandler(logger), Store: store, Now: time.Now}
}

// sessionUser devolve o usuário só se ele chegou pela sessão do site.
func (h *APITokensHandler) sessionUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	claims, ok := middleware.GetAuthClaims(r.Context())
	uid, okID := middleware.GetUserID(r.Context())
	if !ok || !okID {
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return "", false
	}
	if claims.Scope != "" {
		writeError(w, http.StatusForbidden, "tokens de API só são gerenciados pelo site")
		return "", false
	}
	return uid.String(), true
}

func (h *APITokensHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sessionUser(w, r)
	if !ok {
		return
	}
	list, err := h.Store.List(r.Context(), userID)
	if err != nil {
		h.Logger.Error("api tokens: listar", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	if list == nil {
		list = []apitokens.Token{}
	}
	writeJSON(w, http.StatusOK, list)
}

type createAPITokenRequest struct {
	Name string `json:"name"`
	// Dias até vencer (1 a 365). Ausente: 90. null explícito: nunca vence.
	ExpiresInDays json.RawMessage `json:"expires_in_days"`
}

type createAPITokenResponse struct {
	apitokens.Token
	// O token aparece só nesta resposta: o servidor guarda apenas o hash.
	Secret string `json:"token"`
}

func (h *APITokensHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sessionUser(w, r)
	if !ok {
		return
	}
	var body createAPITokenRequest
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, ErrInvalidRequestBody.Error())
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > apiTokenNameMax {
		writeError(w, http.StatusBadRequest, "dê um nome ao token (até 60 caracteres)")
		return
	}
	expiresAt, msg := h.parseExpiry(body.ExpiresInDays)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	n, err := h.Store.CountActive(r.Context(), userID)
	if err != nil {
		h.Logger.Error("api tokens: contar", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	if n >= apitokens.MaxActivePerUser {
		writeError(w, http.StatusConflict, "limite de 10 tokens ativos: revogue um antes de criar outro")
		return
	}

	tok, plain, err := h.Store.Create(r.Context(), userID, name, expiresAt)
	if err != nil {
		h.Logger.Error("api tokens: criar", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	// Nunca logar `plain`.
	h.Logger.Info("api tokens: criado", zap.String("user_id", userID), zap.String("token_id", tok.ID))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, createAPITokenResponse{Token: tok, Secret: plain})
}

func (h *APITokensHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sessionUser(w, r)
	if !ok {
		return
	}
	done, err := h.Store.Revoke(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		h.Logger.Error("api tokens: revogar", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	if !done {
		writeError(w, http.StatusNotFound, "token não encontrado ou já revogado")
		return
	}
	h.Logger.Info("api tokens: revogado", zap.String("user_id", userID), zap.String("token_id", r.PathValue("id")))
	w.WriteHeader(http.StatusNoContent)
}

// parseExpiry: ausente → 90 dias; null → nunca vence; número de 1 a 365.
func (h *APITokensHandler) parseExpiry(raw json.RawMessage) (*time.Time, string) {
	days := apiTokenDefaultDay
	if len(raw) > 0 {
		if string(raw) == "null" {
			return nil, ""
		}
		if err := json.Unmarshal(raw, &days); err != nil || days < 1 || days > apiTokenMaxDays {
			return nil, "validade inválida: de 1 a 365 dias, ou null para não vencer"
		}
	}
	t := h.Now().Add(time.Duration(days) * 24 * time.Hour)
	return &t, ""
}

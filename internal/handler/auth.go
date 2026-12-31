package handler

import (
	"encoding/json"
	"hackton-treino/internal/db"
	"hackton-treino/internal/lockout"
	"hackton-treino/internal/repository/secevents"
	"hackton-treino/internal/repository/users"
	"hackton-treino/internal/security"
	"hackton-treino/internal/util"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type AuthHandler struct {
	*BaseHandler
	Users     users.Repository
	Hasher    *security.Hasher
	Jwt       security.TokenProvider
	SecLog    secevents.Repository
	Locker    lockout.Locker
	dummyHash string
	// RegistrationClosed: cadastro de contas novas fechado (REGISTRATION_ENABLED=false).
	RegistrationClosed bool
}

func NewAuthHandler(logger *zap.Logger, conn *pgxpool.Pool, hasher *security.Hasher, jwt security.TokenProvider, secLog secevents.Repository, locker lockout.Locker) *AuthHandler {
	// Pre-computa um hash válido para equalizar o tempo de resposta quando o
	// usuário não existe (evita timing attack / enumeração de e-mails).
	dummyHash, err := hasher.Hash("dummy-timing-protection-value")
	if err != nil {
		logger.Fatal("falha ao pre-computar dummy hash", zap.Error(err))
	}
	return &AuthHandler{
		BaseHandler: NewBaseHandler(logger),
		Users:       users.New(conn),
		Hasher:      hasher,
		Jwt:         jwt,
		SecLog:      secLog,
		Locker:      locker,
		dummyHash:   dummyHash,
	}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if h.RegistrationClosed {
		writeError(w, http.StatusForbidden, "O cadastro de contas novas está fechado.")
		return
	}

	var req Auth
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.Logger.Error("failed to decode register request", zap.Error(err))
		writeError(w, http.StatusBadRequest, ErrInvalidInputData.Error())
		return
	}
	req.Email = NormalizeEmail(req.Email)

	if err := Validate(
		Required("email", req.Email),
		ValidateEmail("email", req.Email),
		Required("password", req.Password),
		MinLength("password", req.Password, 8),
	); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hashedPassword, err := h.Hasher.Hash(req.Password)
	if err != nil {
		h.Logger.Error("failed to hash password", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}

	row, errR := h.Users.QueryInsertAccount(r.Context(), db.QueryInsertAccountParams{Email: req.Email, PasswordHash: hashedPassword})
	if errR != nil {
		h.Logger.Error("failed to insert account", zap.Error(errR))
		writeError(w, http.StatusConflict, "email already in use")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"id": row.ID})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {

	var req Auth
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.Logger.Error("failed to decode login request", zap.Error(err))
		writeError(w, http.StatusBadRequest, ErrInvalidInputData.Error())
		return
	}
	req.Email = NormalizeEmail(req.Email)

	if err := Validate(
		Required("email", req.Email),
		ValidateEmail("email", req.Email),
		Required("password", req.Password),
	); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if h.Locker.IsLocked(r.Context(), req.Email) {
		writeError(w, http.StatusTooManyRequests, "conta temporariamente bloqueada, tente novamente em 15 minutos")
		return
	}

	row, errR := h.Users.QuerySelectAccountByEmail(r.Context(), req.Email)
	if errR != nil && errR.StatusCode != http.StatusNotFound {
		// Falha do banco não é "senha errada": 500, e é erro de verdade no log.
		h.Logger.Error("login: erro ao buscar conta", zap.Error(errR))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	if errR != nil {
		// E-mail não cadastrado é uso normal (digitou errado), não erro do sistema.
		h.Logger.Info("login: e-mail não cadastrado")
		// Timing equalization: run Argon2 even when user doesn't exist to prevent
		// enumeration via response-time difference.
		_, _ = h.Hasher.Verify("dummy-input", h.dummyHash)
		h.Locker.RecordFailure(r.Context(), req.Email)
		h.SecLog.Insert(r.Context(), secevents.InsertParams{
			EventType: db.SecurityEventTypeLoginFailed,
			IP:        util.ClientIP(r),
			Metadata:  []byte(`{"reason":"user_not_found"}`),
		})
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}

	valid, err := h.Hasher.Verify(req.Password, row.PasswordHash)
	if err != nil {
		h.Logger.Error("failed to verify password", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}
	if !valid {
		h.Locker.RecordFailure(r.Context(), req.Email)
		h.SecLog.Insert(r.Context(), secevents.InsertParams{
			EventType: db.SecurityEventTypeLoginFailed,
			IP:        util.ClientIP(r),
			UserID:    row.ID.String(),
			Metadata:  []byte(`{"reason":"invalid_password"}`),
		})
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}

	h.Locker.Reset(r.Context(), req.Email)

	token, err := h.Jwt.Generate(row.ID.String())
	if err != nil {
		h.Logger.Error("failed to generate token", zap.Error(err))
		writeError(w, http.StatusInternalServerError, ErrInternalServerError.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

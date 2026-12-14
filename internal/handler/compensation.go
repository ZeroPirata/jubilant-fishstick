package handler

import (
	"encoding/json"
	"hackton-treino/internal/middleware"
	"hackton-treino/internal/pay"
	"hackton-treino/internal/repository/compensation"
	"hackton-treino/internal/util"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// ── Remuneração: "esta vaga compensa?" ──
// O usuário guarda quanto recebe hoje (Perfil → Remuneração atual) e cada vaga mostra
// salário e benefícios lidos do anúncio, ou a estimativa que ele gravou com a fonte, e
// se o total fica acima ou abaixo do atual.

type CompensationHandler struct {
	*BaseHandler
	Repo compensation.Repository
}

func NewCompensationHandler(logger *zap.Logger, conn *pgxpool.Pool) *CompensationHandler {
	return &CompensationHandler{BaseHandler: NewBaseHandler(logger), Repo: compensation.New(conn)}
}

type compensationView struct {
	Current      *pay.Current `json:"current"`
	MonthlyTotal float64      `json:"monthly_total"`
	UpdatedAt    *time.Time   `json:"updated_at,omitempty"`
}

// Get (GET /users/me/compensation): a remuneração atual (current null = não preenchida).
func (h *CompensationHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}
	c, at, errR := h.Repo.Get(r.Context(), userID)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	out := compensationView{Current: c, UpdatedAt: at}
	if c != nil {
		out.MonthlyTotal = c.MonthlyTotal()
	}
	writeJSON(w, http.StatusOK, out)
}

// Save (PUT /users/me/compensation).
func (h *CompensationHandler) Save(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}
	var body pay.Current
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, ErrInvalidRequestBody.Error())
		return
	}
	c, err := body.Clean()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !c.Set() {
		writeError(w, http.StatusBadRequest, "informe o seu salário")
		return
	}
	if errR := h.Repo.Save(r.Context(), userID, c); errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	now := time.Now()
	writeJSON(w, http.StatusOK, compensationView{Current: &c, MonthlyTotal: c.MonthlyTotal(), UpdatedAt: &now})
}

// Delete (DELETE /users/me/compensation): apaga a remuneração atual.
func (h *CompensationHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}
	if errR := h.Repo.Delete(r.Context(), userID); errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	writeJSON(w, http.StatusOK, compensationView{})
}

// SaveJobEstimate (PUT /jobs/{id}/pay-estimate): grava a estimativa de salário da vaga,
// com a fonte. DELETE apaga.
func (h *CompensationHandler) SaveJobEstimate(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrNotAuthorized.Error())
		return
	}
	jobID, err := util.ParseUUID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "id inválido")
		return
	}
	var est *pay.Estimate
	if r.Method != http.MethodDelete {
		var body pay.Estimate
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, ErrInvalidRequestBody.Error())
			return
		}
		e, err := body.Clean()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		e.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		est = &e
	}
	found, errR := h.Repo.SetJobEstimate(r.Context(), userID, jobID, est)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "vaga não encontrada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"estimate": est})
}

// payText: o texto em que o salário e os benefícios são procurados: o lido da vaga e o
// colado pelo usuário (a descrição colada às vezes traz o que o site não mostra).
func payText(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			b.WriteString(p)
			b.WriteString("\n")
		}
	}
	return b.String()
}

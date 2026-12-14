// Package compensation guarda a remuneração atual do usuário e a estimativa de salário
// de cada vaga (internal/pay).
package compensation

import (
	"context"
	"encoding/json"
	"errors"
	"hackton-treino/internal/db"
	"hackton-treino/internal/pay"
	"hackton-treino/internal/repository"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	// Get devolve nil quando o usuário ainda não preencheu.
	Get(ctx context.Context, userID pgtype.UUID) (*pay.Current, *time.Time, *repository.RepositoryError)
	Save(ctx context.Context, userID pgtype.UUID, c pay.Current) *repository.RepositoryError
	Delete(ctx context.Context, userID pgtype.UUID) *repository.RepositoryError
	// SetJobEstimate grava (ou apaga, com nil) a estimativa da vaga; false quando a
	// vaga não existe ou é de outro usuário.
	SetJobEstimate(ctx context.Context, userID, jobID pgtype.UUID, e *pay.Estimate) (bool, *repository.RepositoryError)
}

type compRepository struct {
	repository.Base
}

func New(conn *pgxpool.Pool) Repository {
	return &compRepository{Base: repository.NewBase(conn)}
}

func (r *compRepository) Get(ctx context.Context, userID pgtype.UUID) (*pay.Current, *time.Time, *repository.RepositoryError) {
	row, err := r.Q.CompensationGet(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, repository.HandleDatabaseError(err)
	}
	var c pay.Current
	if err := json.Unmarshal(row.Data, &c); err != nil {
		return nil, nil, nil
	}
	t := row.UpdatedAt.Time
	return &c, &t, nil
}

func (r *compRepository) Save(ctx context.Context, userID pgtype.UUID, c pay.Current) *repository.RepositoryError {
	data, err := json.Marshal(c)
	if err != nil {
		return repository.HandleDatabaseError(err)
	}
	return repository.HandleDatabaseError(r.Q.CompensationUpsert(ctx, db.CompensationUpsertParams{UserID: userID, Data: data}))
}

func (r *compRepository) Delete(ctx context.Context, userID pgtype.UUID) *repository.RepositoryError {
	return repository.HandleDatabaseError(r.Q.CompensationDelete(ctx, userID))
}

func (r *compRepository) SetJobEstimate(ctx context.Context, userID, jobID pgtype.UUID, e *pay.Estimate) (bool, *repository.RepositoryError) {
	var data []byte
	if e != nil {
		var err error
		if data, err = json.Marshal(e); err != nil {
			return false, repository.HandleDatabaseError(err)
		}
	}
	n, err := r.Q.JobSetPayEstimate(ctx, db.JobSetPayEstimateParams{PayEstimate: data, ID: jobID, UserID: userID})
	return n > 0, repository.HandleDatabaseError(err)
}

// DecodeEstimate lê a coluna jobs.pay_estimate (nil quando vazia ou inválida).
func DecodeEstimate(raw []byte) *pay.Estimate {
	if len(raw) == 0 {
		return nil
	}
	var e pay.Estimate
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil
	}
	return &e
}

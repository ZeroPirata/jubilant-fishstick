-- +goose Up
-- +goose StatementBegin
-- Remuneração (0.8.0): "esta vaga compensa?". O usuário guarda quanto recebe hoje
-- (salário, VR/VA, plano de saúde, PLR...) e cada vaga mostra se fica acima ou abaixo.
-- Os dois ficam em JSONB validado no Go (internal/pay): são poucos campos, lidos e
-- gravados inteiros.
CREATE TABLE IF NOT EXISTS user_compensation (
    user_id    UUID        PRIMARY KEY REFERENCES user_accounts(id) ON DELETE CASCADE,
    data       JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Estimativa de salário de uma vaga cujo anúncio não traz o valor (Glassdoor, Indeed,
-- recrutador...), com a fonte. O que o anúncio diz é lido do texto na hora, não fica
-- gravado.
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS pay_estimate JSONB;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE jobs DROP COLUMN IF EXISTS pay_estimate;
DROP TABLE IF EXISTS user_compensation;
-- +goose StatementEnd

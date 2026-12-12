-- +goose Up
-- +goose StatementBegin
-- Tokens pessoais de API (0.7.0): acesso só de leitura às vagas para ferramentas
-- externas (ex.: um assistente de IA). O token em si nunca é guardado: só o SHA-256
-- dele. `token_prefix` é o começo do token (jp_xxxxxxxx), para o usuário reconhecer
-- qual é qual na lista. Revogar marca `revoked_at`; a linha fica para o histórico.
CREATE TABLE IF NOT EXISTS api_tokens (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID        NOT NULL REFERENCES user_accounts(id) ON DELETE CASCADE,
    name          TEXT        NOT NULL,
    token_prefix  TEXT        NOT NULL,
    token_hash    BYTEA       NOT NULL UNIQUE,
    scope         TEXT        NOT NULL DEFAULT 'read' CHECK (scope IN ('read')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ,
    last_used_at  TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_user ON api_tokens (user_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_tokens;
-- +goose StatementEnd

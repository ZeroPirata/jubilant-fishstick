-- name: QueryInsertApiToken :one
INSERT INTO api_tokens (user_id, name, token_prefix, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, token_prefix, scope, created_at, expires_at, last_used_at, revoked_at;

-- name: QueryListApiTokens :many
-- Tokens do usuário, os ativos primeiro. Nunca devolve o hash.
SELECT id, name, token_prefix, scope, created_at, expires_at, last_used_at, revoked_at
FROM api_tokens
WHERE user_id = $1
ORDER BY (revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())) DESC, created_at DESC
LIMIT 50;

-- name: QueryCountActiveApiTokens :one
SELECT COUNT(*)::int
FROM api_tokens
WHERE user_id = $1
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > now());

-- name: QueryRevokeApiToken :execrows
-- Só o dono revoga, e só uma vez (revogar de novo não muda a data).
UPDATE api_tokens
SET revoked_at = now()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: QueryAuthenticateApiToken :one
-- Token válido: não revogado, não vencido e de usuário ativo. Registra o último uso
-- (no máximo uma escrita por minuto por token).
UPDATE api_tokens t
SET last_used_at = CASE
        WHEN t.last_used_at IS NULL OR t.last_used_at < now() - INTERVAL '1 minute' THEN now()
        ELSE t.last_used_at
    END
FROM user_accounts u
WHERE t.token_hash = $1
  AND t.revoked_at IS NULL
  AND (t.expires_at IS NULL OR t.expires_at > now())
  AND u.id = t.user_id
  AND u.deleted_at IS NULL
RETURNING t.id, t.user_id, t.scope, t.expires_at;

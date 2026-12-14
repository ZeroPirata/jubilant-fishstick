-- name: CompensationGet :one
SELECT data, updated_at FROM user_compensation WHERE user_id = @user_id;

-- name: CompensationUpsert :exec
INSERT INTO user_compensation (user_id, data, updated_at)
VALUES (@user_id, @data, now())
ON CONFLICT (user_id) DO UPDATE SET data = EXCLUDED.data, updated_at = now();

-- name: CompensationDelete :exec
DELETE FROM user_compensation WHERE user_id = @user_id;

-- name: JobSetPayEstimate :execrows
-- NULL apaga a estimativa.
UPDATE jobs SET pay_estimate = sqlc.narg('pay_estimate')
WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL;

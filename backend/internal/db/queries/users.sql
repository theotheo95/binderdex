-- name: UpsertUser :one
-- Signing in with a code creates the account the first time.
INSERT INTO users (email)
VALUES ($1)
ON CONFLICT (email) DO UPDATE SET email = users.email
RETURNING id, email, created_at;

-- name: GetUserByID :one
SELECT id, email, created_at FROM users WHERE id = $1;

-- name: SaveLoginCode :one
-- Stores a new code unless one was sent in the last minute (then no row).
INSERT INTO login_codes (email, code_hash, expires_at)
VALUES (@email, @code_hash, @expires_at)
ON CONFLICT (email) DO UPDATE
SET code_hash = EXCLUDED.code_hash, attempts = 0,
    expires_at = EXCLUDED.expires_at, created_at = now()
WHERE login_codes.created_at < now() - interval '1 minute'
RETURNING email;

-- name: UseLoginCodeAttempt :one
-- Counts a guess against the live code and returns its hash; no row when
-- there is no code, it has expired, or its guesses are used up.
UPDATE login_codes
SET attempts = attempts + 1
WHERE email = @email AND expires_at > now() AND attempts < @max_attempts::smallint
RETURNING code_hash;

-- name: DeleteLoginCode :exec
DELETE FROM login_codes WHERE email = $1;

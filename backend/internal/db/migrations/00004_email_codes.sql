-- +goose Up
-- Sign-in is passwordless: a one-time code sent by email.
ALTER TABLE users DROP COLUMN password_hash;

-- At most one live code per email; requesting a new one replaces it.
CREATE TABLE login_codes (
    email      CITEXT      PRIMARY KEY,
    code_hash  BYTEA       NOT NULL,
    attempts   SMALLINT    NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE login_codes;
ALTER TABLE users ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';

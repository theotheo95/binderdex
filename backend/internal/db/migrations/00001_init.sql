-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

-- Card catalogue, synced from TCGdex.
CREATE TABLE sets (
    id            TEXT PRIMARY KEY,           -- TCGdex set id, e.g. "sv08"
    name          TEXT        NOT NULL,
    series        TEXT        NOT NULL,
    release_date  DATE,
    printed_total INT         NOT NULL DEFAULT 0, -- number printed on cards (x/191)
    total         INT         NOT NULL DEFAULT 0, -- including secret rares
    logo_url      TEXT,
    symbol_url    TEXT,
    synced_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE cards (
    id          TEXT PRIMARY KEY,             -- TCGdex card id, e.g. "sv08-025"
    set_id      TEXT NOT NULL REFERENCES sets (id) ON DELETE CASCADE,
    local_id    TEXT NOT NULL,                -- number within the set, may be non-numeric ("TG01")
    number_sort INT,                          -- numeric part of local_id, for ordering
    name        TEXT NOT NULL,
    rarity      TEXT,
    image_url   TEXT,
    UNIQUE (set_id, local_id)
);
CREATE INDEX cards_set_order_idx ON cards (set_id, number_sort, local_id);

-- One physical printing of a card: a master set needs every one of these.
CREATE TABLE card_variants (
    id         BIGSERIAL PRIMARY KEY,
    card_id    TEXT     NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    variant    TEXT     NOT NULL,
    sort_order SMALLINT NOT NULL,
    UNIQUE (card_id, variant),
    CHECK (variant IN ('normal', 'holo', 'reverse', 'firstEdition', 'pokeball', 'masterball', 'promo'))
);

-- Users and their collections.
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         CITEXT      NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE collection_items (
    user_id    UUID   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    variant_id BIGINT NOT NULL REFERENCES card_variants (id) ON DELETE CASCADE,
    quantity   INT    NOT NULL DEFAULT 1 CHECK (quantity >= 0),
    PRIMARY KEY (user_id, variant_id)
);

CREATE TABLE binders (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    set_id      TEXT        NOT NULL REFERENCES sets (id),
    name        TEXT        NOT NULL,
    pocket_size SMALLINT    NOT NULL CHECK (pocket_size IN (4, 9, 12)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX binders_user_idx ON binders (user_id);

-- +goose Down
DROP TABLE binders;
DROP TABLE collection_items;
DROP TABLE users;
DROP TABLE card_variants;
DROP TABLE cards;
DROP TABLE sets;

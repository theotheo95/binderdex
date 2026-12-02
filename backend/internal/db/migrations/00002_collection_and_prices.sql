-- +goose Up
-- Market price per printing, in US cents (TCGplayer market price via TCGdex).
ALTER TABLE card_variants
    ADD COLUMN market_price_cents INT,
    ADD COLUMN price_updated_at   TIMESTAMPTZ;

-- A collection row exists while a user owns a printing or wants it.
ALTER TABLE collection_items
    ADD COLUMN wishlist   BOOLEAN     NOT NULL DEFAULT false,
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT collection_items_not_empty CHECK (quantity > 0 OR wishlist);

CREATE INDEX collection_items_variant_idx ON collection_items (variant_id);

-- +goose Down
DROP INDEX collection_items_variant_idx;
ALTER TABLE collection_items
    DROP CONSTRAINT collection_items_not_empty,
    DROP COLUMN updated_at,
    DROP COLUMN wishlist;
ALTER TABLE card_variants
    DROP COLUMN price_updated_at,
    DROP COLUMN market_price_cents;

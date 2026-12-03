-- +goose Up
-- Cardmarket price trend per printing, in euro cents (via TCGdex). The
-- existing market_price_cents column holds TCGplayer prices in US cents.
ALTER TABLE card_variants ADD COLUMN cardmarket_price_cents INT;

-- +goose Down
ALTER TABLE card_variants DROP COLUMN cardmarket_price_cents;

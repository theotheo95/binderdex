-- +goose Up
-- Printings now come from TCGdex's detailed variants: patterned reverses
-- ("reverse-pokeball"), Cosmos holos ("holo-cosmos"), stamped promos
-- ("normal~worlds-2024~staff")... too many to list, so check the shape.
ALTER TABLE card_variants DROP CONSTRAINT card_variants_variant_check;
ALTER TABLE card_variants ADD CONSTRAINT card_variants_variant_check
    CHECK (variant ~ '^[A-Za-z0-9]+(-[A-Za-z0-9-]+)?(~[A-Za-z0-9-]+)*$');

-- +goose Down
DELETE FROM card_variants
WHERE variant NOT IN ('normal', 'holo', 'reverse', 'firstEdition', 'pokeball', 'masterball', 'promo');
ALTER TABLE card_variants DROP CONSTRAINT card_variants_variant_check;
ALTER TABLE card_variants ADD CONSTRAINT card_variants_variant_check
    CHECK (variant IN ('normal', 'holo', 'reverse', 'firstEdition', 'pokeball', 'masterball', 'promo'));

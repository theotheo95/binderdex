-- name: ListSets :many
SELECT * FROM sets
ORDER BY release_date DESC NULLS LAST, id;

-- name: GetSet :one
SELECT * FROM sets WHERE id = $1;

-- name: UpsertSet :exec
INSERT INTO sets (id, name, series, release_date, printed_total, total, logo_url, symbol_url, synced_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (id) DO UPDATE SET
    name          = EXCLUDED.name,
    series        = EXCLUDED.series,
    release_date  = EXCLUDED.release_date,
    printed_total = EXCLUDED.printed_total,
    total         = EXCLUDED.total,
    logo_url      = EXCLUDED.logo_url,
    symbol_url    = EXCLUDED.symbol_url,
    synced_at     = now();

-- name: UpsertCard :exec
INSERT INTO cards (id, set_id, local_id, number_sort, name, rarity, image_url)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
    local_id    = EXCLUDED.local_id,
    number_sort = EXCLUDED.number_sort,
    name        = EXCLUDED.name,
    rarity      = EXCLUDED.rarity,
    image_url   = EXCLUDED.image_url;

-- name: UpsertCardVariant :exec
INSERT INTO card_variants (card_id, variant, sort_order)
VALUES ($1, $2, $3)
ON CONFLICT (card_id, variant) DO UPDATE SET sort_order = EXCLUDED.sort_order;

-- name: ListSetVariants :many
-- Every printing in a set, in binder order: card number, then variant.
SELECT
    v.id        AS variant_id,
    v.variant,
    c.id        AS card_id,
    c.local_id,
    c.name,
    c.rarity,
    c.image_url
FROM card_variants v
JOIN cards c ON c.id = v.card_id
WHERE c.set_id = $1
ORDER BY c.number_sort NULLS LAST, c.local_id, v.sort_order;

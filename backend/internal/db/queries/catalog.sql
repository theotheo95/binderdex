-- name: ListSets :many
-- All sets with collection progress for a user (zero when user_id is null).
SELECT
    s.*,
    count(v.id)::int                                            AS total_variants,
    count(ci.variant_id) FILTER (WHERE ci.quantity > 0)::int    AS owned_variants
FROM sets s
LEFT JOIN cards c            ON c.set_id = s.id
LEFT JOIN card_variants v    ON v.card_id = c.id
LEFT JOIN collection_items ci ON ci.variant_id = v.id AND ci.user_id = sqlc.narg(user_id)
GROUP BY s.id
ORDER BY s.release_date DESC NULLS LAST, s.id;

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
    set_id      = EXCLUDED.set_id,
    local_id    = EXCLUDED.local_id,
    number_sort = EXCLUDED.number_sort,
    name        = EXCLUDED.name,
    rarity      = EXCLUDED.rarity,
    image_url   = EXCLUDED.image_url;

-- name: DeleteEmptySet :exec
-- Removes a set row once its cards have moved elsewhere (see catalog.subsets).
DELETE FROM sets s
WHERE s.id = $1 AND NOT EXISTS (SELECT 1 FROM cards c WHERE c.set_id = s.id);

-- name: DeleteStaleVariants :many
-- Removes a card's printings that TCGdex no longer lists, unless someone
-- has tracked them (those are kept, and returned so the sync can log them).
WITH stale AS (
    SELECT v.id, v.variant,
           EXISTS (SELECT 1 FROM collection_items ci WHERE ci.variant_id = v.id) AS collected
    FROM card_variants v
    WHERE v.card_id = @card_id AND NOT (v.variant = ANY (@keep::text[]))
), deleted AS (
    DELETE FROM card_variants v USING stale s WHERE v.id = s.id AND NOT s.collected
)
SELECT variant FROM stale WHERE collected;

-- name: UpsertCardVariant :exec
-- market_price_cents: TCGplayer, US cents. cardmarket_price_cents: Cardmarket, euro cents.
INSERT INTO card_variants (card_id, variant, sort_order, market_price_cents, cardmarket_price_cents, price_updated_at)
VALUES ($1, $2, $3, $4, $5, CASE WHEN $4::int IS NULL AND $5::int IS NULL THEN NULL ELSE now() END)
ON CONFLICT (card_id, variant) DO UPDATE SET
    sort_order             = EXCLUDED.sort_order,
    market_price_cents     = EXCLUDED.market_price_cents,
    cardmarket_price_cents = EXCLUDED.cardmarket_price_cents,
    price_updated_at       = EXCLUDED.price_updated_at;

-- name: ListSetVariants :many
-- Every printing in a set, in binder order, with the user's collection state.
SELECT
    v.id                            AS variant_id,
    v.variant,
    v.market_price_cents,
    v.cardmarket_price_cents,
    c.id                            AS card_id,
    c.local_id,
    c.name,
    c.rarity,
    c.image_url,
    coalesce(ci.quantity, 0)::int   AS quantity,
    coalesce(ci.wishlist, false)    AS wishlist
FROM card_variants v
JOIN cards c ON c.id = v.card_id
LEFT JOIN collection_items ci ON ci.variant_id = v.id AND ci.user_id = sqlc.narg(user_id)
WHERE c.set_id = sqlc.arg(set_id)
ORDER BY c.number_sort NULLS LAST, c.local_id, v.sort_order;

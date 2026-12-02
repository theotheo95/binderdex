-- name: UpsertCollectionItem :one
INSERT INTO collection_items (user_id, variant_id, quantity, wishlist, updated_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (user_id, variant_id) DO UPDATE SET
    quantity   = EXCLUDED.quantity,
    wishlist   = EXCLUDED.wishlist,
    updated_at = now()
RETURNING variant_id, quantity, wishlist;

-- name: DeleteCollectionItem :exec
DELETE FROM collection_items WHERE user_id = $1 AND variant_id = $2;

-- name: VariantExists :one
SELECT EXISTS (SELECT 1 FROM card_variants WHERE id = $1);

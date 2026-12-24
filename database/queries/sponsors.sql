-- name: CreateSponsor :one
INSERT INTO sponsors (
    name,
    variant,
    address,
    email,
    phone,
    logo,
    hidden,
    hide_donations
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetSponsorByID :one
SELECT *
FROM sponsors
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: GetSponsorByIDForUpdate :one
SELECT *
FROM sponsors
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1
FOR UPDATE;

-- name: UpdateSponsor :one
UPDATE sponsors
SET
    name = $2,
    variant = $3,
    address = $4,
    email = $5,
    phone = $6,
    logo = $7,
    hidden = $8,
    hide_donations = $9,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteSponsor :one
UPDATE sponsors
SET
    deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, deleted_at;

-- name: ListSponsors :many
SELECT *
FROM sponsors
WHERE deleted_at IS NULL
  AND (sqlc.narg('hidden')::boolean IS NULL OR hidden = sqlc.narg('hidden'))
  AND (sqlc.narg('variant')::sponsor_variant IS NULL OR variant = sqlc.narg('variant'))
  AND (sqlc.narg('search')::text IS NULL OR name ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\')
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountSponsors :one
SELECT COUNT(*)
FROM sponsors
WHERE deleted_at IS NULL
  AND (sqlc.narg('hidden')::boolean IS NULL OR hidden = sqlc.narg('hidden'))
  AND (sqlc.narg('variant')::sponsor_variant IS NULL OR variant = sqlc.narg('variant'))
  AND (sqlc.narg('search')::text IS NULL OR name ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\');

-- name: SponsorExists :one
SELECT EXISTS(
    SELECT 1 FROM sponsors
    WHERE id = $1 AND deleted_at IS NULL
)::bool;

-- name: GetSponsorStats :one
SELECT 
    -- Donation Status Breakdown
    COUNT(*)::BIGINT AS total_donations,
    COUNT(*) FILTER (WHERE d.status = 'completed')::BIGINT AS completed_donations,
    COUNT(*) FILTER (WHERE d.status IN ('open', 'closed'))::BIGINT AS active_donations,
    COUNT(*) FILTER (WHERE d.status = 'cancelled')::BIGINT AS cancelled_donations,
    
    -- Food metrics from completed donations
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit = 'kg' THEN f.quantity
            WHEN d.status = 'completed' AND f.unit = 'g' THEN f.quantity / 1000.0
            ELSE 0 
        END
    ), 0)::NUMERIC(12,2) AS total_weight_kg,
    
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit = 'l' THEN f.quantity
            WHEN d.status = 'completed' AND f.unit = 'ml' THEN f.quantity / 1000.0
            ELSE 0 
        END
    ), 0)::NUMERIC(12,2) AS total_volume_liters,
    
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit IN ('portion', 'pack', 'piece') THEN f.quantity
            ELSE 0 
        END
    ), 0)::NUMERIC(12,2) AS total_portions,

    COALESCE(COUNT(DISTINCT f.food_item_id) FILTER (WHERE d.status = 'completed'), 0)::BIGINT AS total_food_items
FROM donations d
LEFT JOIN foods f ON f.donation_id = d.id AND f.is_spoiled = FALSE
WHERE d.sponsor_id = $1 
  AND d.deleted_at IS NULL;


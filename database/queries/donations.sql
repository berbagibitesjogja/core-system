-- name: CreateDonation :one
INSERT INTO donations (
    sponsor_id,
    created_by,
    event_at,
    quota,
    hero_quota,
    remain,
    address,
    maps,
    message,
    status,
    hide_from_public,
    hide_sponsor,
    program,
    documentation_url,
    enable_qr_checkin,
    qr_token
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
RETURNING id, sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, program, documentation_url, hide_from_public, hide_sponsor, enable_qr_checkin, qr_token, created_at, updated_at, deleted_at;

-- name: GetDonationByIDForUpdate :one
SELECT id, sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, program, documentation_url, hide_from_public, hide_sponsor, enable_qr_checkin, qr_token, created_at, updated_at, deleted_at
FROM donations
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1
FOR UPDATE;

-- name: GetDonationDetailsByID :one
SELECT
    d.id, d.sponsor_id, d.created_by, d.event_at, d.quota, d.hero_quota, d.remain,
    d.address, d.maps, d.message, d.status, d.program, d.documentation_url, d.hide_from_public, d.hide_sponsor, d.enable_qr_checkin, d.qr_token,
    d.created_at, d.updated_at, d.deleted_at,
    s.name AS sponsor_name,
    s.logo AS sponsor_logo,
    s.hidden AS sponsor_hidden,
    s.hide_donations AS sponsor_hide_donations,
    s.deleted_at AS sponsor_deleted_at,
    s.email AS sponsor_email,
    s.phone AS sponsor_phone,
    s.address AS sponsor_address,
    u.email AS created_by_email
FROM donations d
JOIN sponsors s ON s.id = d.sponsor_id
LEFT JOIN users u ON u.id = d.created_by
WHERE d.id = $1 AND d.deleted_at IS NULL
LIMIT 1;

-- name: UpdateDonation :one
UPDATE donations
SET
    sponsor_id = $2,
    event_at = $3,
    quota = $4,
    hero_quota = $5,
    remain = $6,
    address = $7,
    maps = $8,
    message = $9,
    status = $10,
    hide_from_public = $11,
    hide_sponsor = $12,
    program = $13,
    documentation_url = $14,
    enable_qr_checkin = $15,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, program, documentation_url, hide_from_public, hide_sponsor, enable_qr_checkin, qr_token, created_at, updated_at, deleted_at;

-- name: UpdateDonationStatus :one
UPDATE donations
SET
    status = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, sponsor_id, created_by, event_at, quota, hero_quota, remain, address, maps, message, status, program, documentation_url, hide_from_public, hide_sponsor, created_at, updated_at, deleted_at;

-- name: SoftDeleteDonation :one
UPDATE donations
SET
    deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, deleted_at;

-- name: ListDonationsStaff :many
SELECT
    d.id, d.sponsor_id, d.created_by, d.event_at, d.quota, d.hero_quota, d.remain,
    d.address, d.maps, d.message, d.status, d.program, d.documentation_url, d.hide_from_public, d.hide_sponsor, d.enable_qr_checkin, d.qr_token,
    d.created_at, d.updated_at, d.deleted_at,
    s.name AS sponsor_name,
    s.logo AS sponsor_logo,
    s.hidden AS sponsor_hidden,
    s.hide_donations AS sponsor_hide_donations,
    s.deleted_at AS sponsor_deleted_at,
    s.email AS sponsor_email,
    s.phone AS sponsor_phone,
    s.address AS sponsor_address,
    u.email AS created_by_email
FROM donations d
JOIN sponsors s ON s.id = d.sponsor_id
LEFT JOIN users u ON u.id = d.created_by
WHERE d.deleted_at IS NULL
  AND (sqlc.narg('status')::donation_status IS NULL OR d.status = sqlc.narg('status'))
  AND (sqlc.narg('search')::text IS NULL OR d.address ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\' OR s.name ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\')
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'))
ORDER BY d.event_at DESC
LIMIT $1 OFFSET $2;

-- name: CountDonationsStaff :one
SELECT COUNT(*)
FROM donations d
JOIN sponsors s ON s.id = d.sponsor_id
WHERE d.deleted_at IS NULL
  AND (sqlc.narg('status')::donation_status IS NULL OR d.status = sqlc.narg('status'))
  AND (sqlc.narg('search')::text IS NULL OR d.address ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\' OR s.name ILIKE '%' || sqlc.narg('search') || '%' ESCAPE '\')
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'));

-- name: ListDonationsPublicOpen :many
SELECT
    d.id, d.event_at, d.quota, d.hero_quota, d.remain,
    d.address, d.maps, d.message, d.status, d.program, d.documentation_url, d.hide_sponsor,
    d.created_at, d.updated_at,
    s.id AS sponsor_id,
    s.name AS sponsor_name,
    s.logo AS sponsor_logo,
    (s.hidden OR s.hide_donations OR s.deleted_at IS NOT NULL)::boolean AS sponsor_hidden
FROM donations d
JOIN sponsors s ON s.id = d.sponsor_id
WHERE d.deleted_at IS NULL
  AND d.hide_from_public = FALSE
  AND (d.status = 'open' OR d.status = 'closed')
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'))
ORDER BY d.event_at ASC
LIMIT $1 OFFSET $2;

-- name: CountDonationsPublicOpen :one
SELECT COUNT(*)
FROM donations d
WHERE d.deleted_at IS NULL
  AND d.hide_from_public = FALSE
  AND (d.status = 'open' OR d.status = 'closed')
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'));

-- name: ListDonationsPublicPast :many
SELECT
    d.id, d.event_at, d.quota, d.hero_quota, d.remain,
    d.address, d.maps, d.message, d.status, d.program, d.documentation_url, d.hide_sponsor,
    d.created_at, d.updated_at,
    s.id AS sponsor_id,
    s.name AS sponsor_name,
    s.logo AS sponsor_logo,
    (s.hidden OR s.hide_donations OR s.deleted_at IS NOT NULL)::boolean AS sponsor_hidden
FROM donations d
JOIN sponsors s ON s.id = d.sponsor_id
WHERE d.deleted_at IS NULL
  AND d.hide_from_public = FALSE
  AND d.status = 'completed'
  AND d.event_at >= $1
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'))
ORDER BY d.event_at DESC
LIMIT $2 OFFSET $3;

-- name: CountDonationsPublicPast :one
SELECT COUNT(*)
FROM donations d
WHERE d.deleted_at IS NULL
  AND d.hide_from_public = FALSE
  AND d.status = 'completed'
  AND d.event_at >= $1
  AND (sqlc.narg('sponsor_id')::uuid IS NULL OR d.sponsor_id = sqlc.narg('sponsor_id'))
  AND (sqlc.narg('program')::donation_program IS NULL OR d.program = sqlc.narg('program'));

-- name: TryAdvisoryXactLock :one
SELECT pg_try_advisory_xact_lock($1::bigint) AS locked;

-- name: AutoCompleteDonations :many
UPDATE donations
SET status = 'completed', updated_at = NOW()
WHERE deleted_at IS NULL
  AND (status = 'open' OR status = 'closed')
  AND event_at <= $1
RETURNING id;

-- name: DonationExists :one
SELECT EXISTS(
    SELECT 1 FROM donations
    WHERE id = $1 AND deleted_at IS NULL
)::bool;

-- name: GetGlobalDonationStats :one
SELECT
    -- Completed donation events
    COUNT(DISTINCT d.id) FILTER (WHERE d.status = 'completed')::BIGINT AS total_donations_completed,
    
    -- Active unique sponsors with completed donations
    COUNT(DISTINCT d.sponsor_id) FILTER (WHERE d.status = 'completed')::BIGINT AS total_sponsors_active,
    
    -- Rescued Food Metrics (from completed donations)
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit = 'kg' THEN f.quantity
            WHEN d.status = 'completed' AND f.unit = 'g' THEN f.quantity / 1000.0
            ELSE 0 
        END
    ), 0)::NUMERIC(14,2) AS total_weight_kg,
    
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit = 'l' THEN f.quantity
            WHEN d.status = 'completed' AND f.unit = 'ml' THEN f.quantity / 1000.0
            ELSE 0 
        END
    ), 0)::NUMERIC(14,2) AS total_volume_liters,
    
    COALESCE(SUM(
        CASE 
            WHEN d.status = 'completed' AND f.unit IN ('portion', 'pack', 'piece') THEN f.quantity
            ELSE 0 
        END
    ), 0)::NUMERIC(14,2) AS total_portions,

    -- Total beneficiaries served (total attended attendances across hero & staff)
    (
        (SELECT COUNT(*)::BIGINT FROM hero_attendances ha 
         JOIN donations d2 ON d2.id = ha.donation_id 
         WHERE ha.status = 'attended' AND d2.deleted_at IS NULL)
        +
        (SELECT COUNT(*)::BIGINT FROM staff_attendances sa 
         JOIN war_slots ws ON ws.id = sa.war_slot_id 
         JOIN donations d3 ON d3.id = ws.donation_id 
         WHERE sa.status = 'attended' AND ws.deleted_at IS NULL AND d3.deleted_at IS NULL)
    )::BIGINT AS total_beneficiaries_served
FROM donations d
LEFT JOIN foods f ON f.donation_id = d.id AND f.is_spoiled = FALSE
WHERE d.deleted_at IS NULL;


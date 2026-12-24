-- name: CreateReimbursement :one
INSERT INTO reimbursements (
    user_id,
    amount,
    method,
    target,
    notes,
    status
) VALUES (
    $1, $2, $3, $4, $5, 'pending'
)
RETURNING id, user_id, amount, method, target, notes, status, payment_proof, paid_by, paid_at, rejection_reason, reference_number, created_at, updated_at, deleted_at;

-- name: AddReimbursementFile :one
INSERT INTO reimbursement_files (
    reimbursement_id,
    file_id
) VALUES (
    $1, $2
)
RETURNING id, reimbursement_id, file_id, created_at;

-- name: GetReimbursementByID :one
SELECT 
    r.id, r.user_id, r.amount, r.method, r.target, r.notes, r.status, 
    r.payment_proof, r.paid_by, r.paid_at, r.rejection_reason, r.reference_number,
    r.created_at, r.updated_at, r.deleted_at,
    u.name AS applicant_name,
    u.email AS applicant_email,
    u.profile_pic AS applicant_avatar_id,
    u.pfp_external_url AS applicant_oauth_avatar,
    p.name AS paid_by_name
FROM reimbursements r
JOIN users u ON u.id = r.user_id
LEFT JOIN users p ON p.id = r.paid_by
WHERE r.id = $1 AND r.deleted_at IS NULL
LIMIT 1;

-- name: ListReimbursementFilesByReimbursementID :many
SELECT id, reimbursement_id, file_id, created_at
FROM reimbursement_files
WHERE reimbursement_id = $1
ORDER BY created_at ASC;

-- name: DeleteReimbursementFilesByReimbursementID :exec
DELETE FROM reimbursement_files
WHERE reimbursement_id = $1;

-- name: UpdateReimbursement :one
UPDATE reimbursements
SET
    amount = $2,
    method = $3,
    target = $4,
    notes = $5,
    status = $6,
    payment_proof = $7,
    paid_by = $8,
    paid_at = $9,
    rejection_reason = $10,
    reference_number = $11,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, user_id, amount, method, target, notes, status, payment_proof, paid_by, paid_at, rejection_reason, reference_number, created_at, updated_at, deleted_at;

-- name: SoftDeleteReimbursement :one
UPDATE reimbursements
SET
    deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, deleted_at;

-- name: ListReimbursements :many
SELECT 
    r.id, r.user_id, r.amount, r.method, r.target, r.notes, r.status, 
    r.payment_proof, r.paid_by, r.paid_at, r.rejection_reason, r.reference_number,
    r.created_at, r.updated_at, r.deleted_at,
    u.name AS applicant_name,
    u.email AS applicant_email,
    u.profile_pic AS applicant_avatar_id,
    u.pfp_external_url AS applicant_oauth_avatar,
    p.name AS paid_by_name
FROM reimbursements r
JOIN users u ON u.id = r.user_id
LEFT JOIN users p ON p.id = r.paid_by
WHERE r.deleted_at IS NULL
  AND (sqlc.narg('user_id')::uuid IS NULL OR r.user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('status')::text IS NULL OR r.status = sqlc.narg('status'))
  AND (sqlc.narg('search')::text IS NULL OR (r.notes ILIKE '%' || sqlc.narg('search') || '%' OR r.target ILIKE '%' || sqlc.narg('search') || '%'))
ORDER BY r.created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountReimbursements :one
SELECT COUNT(*)
FROM reimbursements
WHERE deleted_at IS NULL
  AND (sqlc.narg('user_id')::uuid IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('search')::text IS NULL OR (notes ILIKE '%' || sqlc.narg('search') || '%' OR target ILIKE '%' || sqlc.narg('search') || '%'));

-- name: GetReimbursementStats :one
SELECT
    COALESCE(SUM(amount) FILTER (WHERE status = 'pending'), 0)::BIGINT AS pending_amount,
    COALESCE(SUM(amount) FILTER (WHERE status = 'completed' AND paid_at >= date_trunc('month', NOW())), 0)::BIGINT AS disbursed_this_month,
    COUNT(*) FILTER (WHERE status = 'completed' AND paid_at >= date_trunc('month', NOW()))::BIGINT AS completed_count_this_month,
    COUNT(*) FILTER (WHERE created_at >= date_trunc('year', NOW()))::BIGINT AS total_claims_year,
    COALESCE(ROUND(AVG(amount) FILTER (WHERE status = 'completed')), 0)::BIGINT AS avg_amount_per_claim
FROM reimbursements
WHERE deleted_at IS NULL;


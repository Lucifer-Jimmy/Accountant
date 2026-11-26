-- Allocation buckets, plans and targets.

-- name: ListBuckets :many
SELECT * FROM buckets ORDER BY id;

-- name: ListAllocationPlans :many
SELECT * FROM allocation_plans ORDER BY id;

-- name: GetAllocationPlan :one
SELECT * FROM allocation_plans WHERE id = ?;

-- name: ListAllocationTargets :many
SELECT * FROM allocation_targets ORDER BY allocation_plan_id, bucket_id;

-- name: DeactivateAllocationPlans :exec
-- Clears the active flag from every plan; the caller then activates one.
UPDATE allocation_plans SET is_active = 0 WHERE is_active = 1;

-- name: ActivateAllocationPlan :exec
UPDATE allocation_plans SET is_active = 1 WHERE id = ?;

-- name: CreateAllocationPlan :one
INSERT INTO allocation_plans (name) VALUES (?) RETURNING *;

-- name: RenameAllocationPlan :exec
UPDATE allocation_plans SET name = ? WHERE id = ?;

-- name: DeleteAllocationPlan :exec
DELETE FROM allocation_plans WHERE id = ?;

-- name: UpsertAllocationTarget :exec
INSERT INTO allocation_targets (allocation_plan_id, bucket_id, ratio_bp)
VALUES (?, ?, ?)
ON CONFLICT (allocation_plan_id, bucket_id) DO UPDATE SET ratio_bp = excluded.ratio_bp;

-- name: DeleteAllocationTargets :exec
DELETE FROM allocation_targets WHERE allocation_plan_id = ?;

-- name: CountAllocationPlans :one
SELECT COUNT(*) FROM allocation_plans;

-- name: GetActiveAllocationPlan :one
SELECT * FROM allocation_plans WHERE is_active = 1;

-- name: CreateUser :one
INSERT INTO users (username, email, password_hash, status)
VALUES ($1, $2, $3, 'active')
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 LIMIT 1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1 LIMIT 1;

-- name: UpdateUser :one
UPDATE users
SET username = $2, email = $3
WHERE id = $1
RETURNING *;

-- name: UpdateUserStatus :exec
UPDATE users SET status = $2 WHERE id = $1;

-- name: ListUsers :many
SELECT * FROM users
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: GetRolesForUser :many
SELECT r.* FROM roles r
JOIN user_roles ur ON ur.role_id = r.id
WHERE ur.user_id = $1;

-- name: GetPermissionsForUser :many
SELECT DISTINCT p.slug
FROM permissions p
JOIN role_permissions rp ON rp.permission_id = p.id
JOIN user_roles ur ON ur.role_id = rp.role_id
WHERE ur.user_id = $1;

-- name: AssignRoleToUser :exec
INSERT INTO user_roles (user_id, role_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RevokeRoleFromUser :exec
DELETE FROM user_roles
WHERE user_id = $1 AND role_id = $2;

-- name: GetRoleByName :one
SELECT * FROM roles WHERE name = $1 LIMIT 1;

-- name: GetAllRoles :many
SELECT * FROM roles ORDER BY name;

-- name: CreateRole :one
INSERT INTO roles (name, description, is_system)
VALUES ($1, $2, false)
RETURNING *;

-- name: UpdateRole :one
UPDATE roles
SET description = $2
WHERE id = $1 AND is_system = false
RETURNING *;

-- name: DeleteRole :exec
DELETE FROM roles
WHERE id = $1 AND is_system = false;

-- name: GetAllPermissions :many
SELECT * FROM permissions ORDER BY slug;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetRefreshToken :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1 AND expires_at > NOW()
LIMIT 1;

-- name: DeleteAllRefreshTokensForUser :exec
DELETE FROM refresh_tokens WHERE user_id = $1;

-- name: BlockToken :exec
INSERT INTO token_blocklist (jti, expires_at)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: IsTokenBlocked :one
SELECT EXISTS (
    SELECT 1 FROM token_blocklist WHERE jti = $1 AND expires_at > NOW()
);

-- name: LogAudit :exec
INSERT INTO identity_audit_log (actor_id, action, resource)
VALUES ($1, $2, $3);

-- name: GetPermissionsForRole :many
SELECT p.slug FROM permissions p
JOIN role_permissions rp ON rp.permission_id = p.id
WHERE rp.role_id = $1;

-- name: AddPermissionToRole :exec
INSERT INTO role_permissions (role_id, permission_id)
SELECT $1, id FROM permissions WHERE slug = $2
ON CONFLICT DO NOTHING;

-- name: DeletePermissionsForRole :exec
DELETE FROM role_permissions WHERE role_id = $1;

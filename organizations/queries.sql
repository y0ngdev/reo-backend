-- name: CreateOrganization :one
INSERT INTO organizations (id, name, api_key_hash)
VALUES ($1, $2, $3)
RETURNING id, name, created_at;

-- name: GetOrganizationIDByKeyHash :one
SELECT id FROM organizations WHERE api_key_hash = $1;

-- name: GetOrganization :one
SELECT id, name FROM organizations WHERE id = $1;

-- name: ReplaceAPIKey :exec
UPDATE organizations SET api_key_hash = $2 WHERE id = $1;

-- name: AddMember :exec
INSERT INTO memberships (organization_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (organization_id, user_id) DO NOTHING;

-- name: ListUserOrganizations :many
SELECT o.id, o.name, m.role
FROM memberships m
JOIN organizations o ON o.id = m.organization_id
WHERE m.user_id = $1
ORDER BY m.created_at, o.id;

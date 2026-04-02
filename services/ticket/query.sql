-- name: CreateTicket :one
INSERT INTO tickets (customer_id, title, description, category, priority, status)
VALUES ($1, $2, $3, $4, $5, 'new')
RETURNING *;

-- name: GetTicketByID :one
SELECT * FROM tickets WHERE id = $1 LIMIT 1;

-- name: ListTickets :many
SELECT * FROM tickets
WHERE 
  (status = sqlc.narg('status') OR sqlc.narg('status') IS NULL) AND
  (assignee_id = sqlc.narg('assignee_id') OR sqlc.narg('assignee_id') IS NULL) AND
  (customer_id = sqlc.narg('customer_id') OR sqlc.narg('customer_id') IS NULL)
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: UpdateTicketStatus :one
UPDATE tickets
SET status = $2, latest_admin_prompt = $3, ai_feedback = NULL
WHERE id = $1
RETURNING *;

-- name: UpdateTicketFeedback :one
UPDATE tickets
SET ai_feedback = $2
WHERE id = $1
RETURNING *;

-- name: AssignTicket :one
UPDATE tickets
SET assignee_id = $2, status = 'open'
WHERE id = $1 AND status = 'new'
RETURNING *;

-- name: UpdateTicketClassification :one
UPDATE tickets
SET category = $2, priority = $3, ai_confidence = $4, ai_model_used = $5, ai_summary = $6
WHERE id = $1
RETURNING *;

-- name: DeleteTicket :exec
DELETE FROM tickets WHERE id = $1;

-- name: AddComment :one
INSERT INTO comments (ticket_id, author_id, body, visibility)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListCommentsByTicket :many
SELECT * FROM comments
WHERE ticket_id = $1
  AND (visibility = 'public' OR sqlc.arg('include_internal') = true)
ORDER BY created_at ASC;

-- name: LogTicketAudit :exec
INSERT INTO ticket_audit_log (ticket_id, actor_id, action, old_value, new_value)
VALUES ($1, $2, $3, $4, $5);

-- name: GetTicketStats :one
SELECT 
    COUNT(*)::bigint as total_tickets,
    COUNT(*) FILTER (WHERE status = 'open')::bigint as open_tickets,
    COUNT(*) FILTER (WHERE status = 'new')::bigint as new_tickets
FROM tickets;

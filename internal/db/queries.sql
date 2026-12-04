-- name: Configured :one
SELECT EXISTS(SELECT 1 FROM users);

-- name: AddAudit :exec
INSERT INTO audit_log(actor, action, target) VALUES ($1, $2, $3);

-- name: ListAudit :many
SELECT * FROM audit_log ORDER BY id DESC LIMIT $1;

-- name: AddEvent :one
INSERT INTO outbox(type, collection, record_id) VALUES ($1, $2, $3) RETURNING id;

-- name: EventsAfter :many
SELECT * FROM outbox WHERE id > $1 ORDER BY id LIMIT 100;

-- name: CurrentEventID :one
SELECT coalesce(max(id), 0)::bigint FROM outbox;

-- name: SaveNotification :execrows
INSERT INTO notifications (id, user_id, event_id, event_type, payload, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (event_id, user_id) DO NOTHING;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE user_id = @user_id
  AND (NOT @unread_only::boolean OR read_at IS NULL)
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @max_rows;

-- name: CountUnread :one
SELECT count(*) FROM notifications
WHERE user_id = $1 AND read_at IS NULL;

-- name: MarkRead :execrows
UPDATE notifications
SET read_at = COALESCE(read_at, now())
WHERE user_id = $1 AND id = $2;

-- name: MarkAllRead :execrows
UPDATE notifications
SET read_at = now()
WHERE user_id = $1 AND read_at IS NULL;

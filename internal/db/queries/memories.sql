-- name: CreateMemory :one
INSERT INTO memories (
    id,
    session_id,
    title,
    summary,
    created_at
) VALUES (
    ?,
    ?,
    ?,
    ?,
    ?
)
RETURNING *;

-- name: UpsertMemory :one
INSERT INTO memories (id, session_id, title, summary, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(session_id) DO UPDATE SET title = excluded.title, summary = excluded.summary
RETURNING *;

-- name: GetMemory :one
SELECT *
FROM memories
WHERE id = ?;

-- name: GetMemoryBySession :one
SELECT *
FROM memories
WHERE session_id = ?;

-- name: ListMemories :many
SELECT sqlc.embed(memories), sqlc.embed(sessions)
FROM memories JOIN sessions ON sessions.id = memories.session_id
ORDER BY memories.created_at DESC
LIMIT ? OFFSET ?;

-- name: UpdateMemory :one
UPDATE memories
SET
    title = ?,
    summary = ?
WHERE id = ?
RETURNING *;

-- name: SearchMemories :many
SELECT sqlc.embed(memories), sqlc.embed(sessions)
FROM memories
JOIN sessions ON sessions.id = memories.session_id
JOIN memories_fts(sqlc.arg(query)) ON memories.rowid = memories_fts.rowid
ORDER BY bm25(memories_fts, 5, 2, 1)
LIMIT sqlc.arg(limit_val);

-- name: DeleteMemory :exec
DELETE FROM memories
WHERE id = ?;

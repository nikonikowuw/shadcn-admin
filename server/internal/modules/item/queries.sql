-- name: CreateItem :one
INSERT INTO items (id, owner_id, title, description, status)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, owner_id, title, description, status, created_at, updated_at;

-- name: GetItemByID :one
SELECT id, owner_id, title, description, status, created_at, updated_at
FROM items
WHERE id = $1;

-- name: GetItemsByIDs :many
SELECT id, owner_id, title, description, status, created_at, updated_at
FROM items
WHERE id = ANY($1::uuid[])
ORDER BY created_at DESC, id DESC;

-- name: UpdateItem :one
UPDATE items
SET title = $2,
    description = $3,
    status = $4,
    updated_at = NOW()
WHERE id = $1
RETURNING id, owner_id, title, description, status, created_at, updated_at;

-- name: DeleteItem :execrows
DELETE FROM items
WHERE id = $1;

-- name: BatchDeleteItems :execrows
DELETE FROM items
WHERE id = ANY($1::uuid[]) AND owner_id = $2;

-- name: BatchUpdateItemsStatus :execrows
UPDATE items
SET status = $3,
    updated_at = NOW()
WHERE id = ANY($1::uuid[]) AND owner_id = $2;

-- name: BatchDeleteItemsByIDs :execrows
DELETE FROM items
WHERE id = ANY($1::uuid[]);

-- name: BatchUpdateItemsStatusByIDs :execrows
UPDATE items
SET status = $2,
    updated_at = NOW()
WHERE id = ANY($1::uuid[]);

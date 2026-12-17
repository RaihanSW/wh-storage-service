package query

const InsertStorage = `
INSERT INTO "Storage".storage
	(name, goods_uid, warehouse_id, block_id, status, x_row, y_row, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
ON CONFLICT DO NOTHING
RETURNING uid;
`

const InsertBulkStorage = `
INSERT INTO "Storage".storage
	(name, goods_uid, warehouse_id, block_id, status, x_row, y_row, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
ON CONFLICT DO NOTHING;
`

const GetStorageByLocation = `
SELECT uid, name, goods_uid, warehouse_id, block_id, status, x_row, y_row,
	created_at, created_by, updated_at, updated_by
FROM "Storage".storage
WHERE warehouse_id = $1
	AND block_id = $2
	AND x_row IS NOT DISTINCT FROM $3
	AND y_row IS NOT DISTINCT FROM $4
LIMIT 1;
`

const StorageLocationExists = `
SELECT EXISTS (
	SELECT 1
	FROM "Storage".storage
	WHERE warehouse_id = $1
		AND block_id = $2
		AND x_row IS NOT DISTINCT FROM $3
		AND y_row IS NOT DISTINCT FROM $4
);
`

const GetAllStorage = `
SELECT s.uid, s.name, s.goods_uid, s.warehouse_id, s.block_id, s.status, s.x_row, s.y_row,
	s.created_at, s.created_by, s.updated_at, s.updated_by, ss.name
FROM "Storage".storage s
JOIN "Storage".storage_status ss ON ss.id = s.status
ORDER BY s.created_at;
`

const GetBlockLayoutDimensionsByID = `
SELECT id, warehouse_id, block_name, x_sum, y_sum
FROM "Storage".block_layout
WHERE id = $1;
`

const GetStorageByBlockID = `
SELECT s.uid, s.name, s.warehouse_id, s.block_id, s.status, ss.name, s.x_row, s.y_row
FROM "Storage".storage s
JOIN "Storage".storage_status ss ON ss.id = s.status
WHERE s.block_id = $1
ORDER BY s.x_row, s.y_row;
`

const GetStorageByUID = `
SELECT s.uid, s.name, s.goods_uid, s.warehouse_id, s.block_id, s.status, s.x_row, s.y_row,
	s.created_at, s.created_by, s.updated_at, s.updated_by, ss.name
FROM "Storage".storage s
JOIN "Storage".storage_status ss ON ss.id = s.status
WHERE s.uid = $1;
`

const UpdateStorageByUID = `
UPDATE "Storage".storage
SET name = $1,
	goods_uid = $2,
	warehouse_id = $3,
	block_id = $4,
	status = $5,
	x_row = $6,
	y_row = $7,
	updated_at = CURRENT_TIMESTAMP,
	updated_by = $8
WHERE uid = $9;
`

const DeleteStorageByUID = `
DELETE FROM "Storage".storage
WHERE uid = $1;
`

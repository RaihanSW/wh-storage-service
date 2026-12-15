package migration

import (
	"database/sql"
	"fmt"
)

func init() {
	Register(Migration{
		Version: "202612150001",
		Name:    "unique_storage_location",
		DBKey:   "warehouse_db",
		Up: func(tx *sql.Tx) error {
			var hasDuplicates bool
			err := tx.QueryRow(`
				SELECT EXISTS (
					SELECT 1
					FROM "Storage".storage
					GROUP BY warehouse_id, block_id, x_row, y_row
					HAVING COUNT(*) > 1
				)
			`).Scan(&hasDuplicates)
			if err != nil {
				return fmt.Errorf("check duplicate storage locations: %w", err)
			}
			if hasDuplicates {
				return fmt.Errorf("cannot add storage location uniqueness: duplicate warehouse_id, block_id, x_row, y_row values already exist")
			}

			statements := []string{
				`CREATE UNIQUE INDEX storage_location_xy_unique
					ON "Storage".storage (warehouse_id, block_id, x_row, y_row)
					WHERE x_row IS NOT NULL AND y_row IS NOT NULL`,
				`CREATE UNIQUE INDEX storage_location_x_null_unique
					ON "Storage".storage (warehouse_id, block_id, y_row)
					WHERE x_row IS NULL AND y_row IS NOT NULL`,
				`CREATE UNIQUE INDEX storage_location_y_null_unique
					ON "Storage".storage (warehouse_id, block_id, x_row)
					WHERE x_row IS NOT NULL AND y_row IS NULL`,
				`CREATE UNIQUE INDEX storage_location_both_null_unique
					ON "Storage".storage (warehouse_id, block_id)
					WHERE x_row IS NULL AND y_row IS NULL`,
			}
			for _, statement := range statements {
				if _, err := tx.Exec(statement); err != nil {
					return fmt.Errorf("create storage location uniqueness index: %w", err)
				}
			}
			return nil
		},
		Down: func(tx *sql.Tx) error {
			statements := []string{
				`DROP INDEX IF EXISTS "Storage".storage_location_xy_unique`,
				`DROP INDEX IF EXISTS "Storage".storage_location_x_null_unique`,
				`DROP INDEX IF EXISTS "Storage".storage_location_y_null_unique`,
				`DROP INDEX IF EXISTS "Storage".storage_location_both_null_unique`,
			}
			for _, statement := range statements {
				if _, err := tx.Exec(statement); err != nil {
					return fmt.Errorf("drop storage location uniqueness index: %w", err)
				}
			}
			return nil
		},
	})
}

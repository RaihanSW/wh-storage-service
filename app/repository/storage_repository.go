package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"wh-storage-service/app/model/entity"
	"wh-storage-service/app/repository/query"
	"wh-storage-service/config"

	"github.com/jackc/pgconn"
)

var ErrStorageLocationConflict = errors.New("storage location already exists")

type storageRepository struct {
	db             *sql.DB
	dbReplica      *sql.DB
	timeout        time.Duration
	timeoutReplica time.Duration
	serviceName    string
}

func NewStorageRepositoryImpl(serviceName string, cfg config.DatabaseConfig, db *sql.DB, cfgReplica config.DatabaseConfig, dbReplica *sql.DB) StorageRepositoryInterface {
	return &storageRepository{
		db:             db,
		dbReplica:      dbReplica,
		timeout:        cfg.Timeout * time.Second,
		timeoutReplica: cfgReplica.Timeout * time.Second,
		serviceName:    serviceName,
	}
}

func (r *storageRepository) InsertStorage(ctx context.Context, data entity.Storage) (entity.Storage, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var uid string
	err := r.db.QueryRowContext(ctx, query.InsertStorage,
		data.Name,
		data.GoodsUID,
		data.WarehouseID,
		data.BlockID,
		data.Status,
		data.XRow,
		data.YRow,
		r.serviceName,
	).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		existing, lookupErr := scanStorageRow(r.db.QueryRowContext(ctx, query.GetStorageByLocation,
			data.WarehouseID,
			data.BlockID,
			data.XRow,
			data.YRow,
		))
		if lookupErr != nil {
			return entity.Storage{}, false, fmt.Errorf("repo.InsertStorage (GetStorageByLocation): %w", lookupErr)
		}
		return existing, false, nil
	}
	if err != nil {
		return entity.Storage{}, false, wrapStorageWriteError("repo.InsertStorage (Scan)", err)
	}

	data.UID = uid
	return data, true, nil
}

func (r *storageRepository) InsertBulkStorage(ctx context.Context, data []entity.Storage) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("repo.InsertBulkStorage (BeginTx): %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, query.InsertBulkStorage)
	if err != nil {
		return 0, fmt.Errorf("repo.InsertBulkStorage (PrepareContext): %w", err)
	}
	defer stmt.Close()

	count := 0
	for _, item := range data {
		result, err := stmt.ExecContext(ctx,
			item.Name,
			item.GoodsUID,
			item.WarehouseID,
			item.BlockID,
			item.Status,
			item.XRow,
			item.YRow,
			r.serviceName,
		)
		if err != nil {
			return 0, wrapStorageWriteError("repo.InsertBulkStorage (ExecContext)", err)
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("repo.InsertBulkStorage (RowsAffected): %w", err)
		}
		if rowsAffected == 0 {
			var locationExists bool
			if err := tx.QueryRowContext(ctx, query.StorageLocationExists,
				item.WarehouseID,
				item.BlockID,
				item.XRow,
				item.YRow,
			).Scan(&locationExists); err != nil {
				return 0, fmt.Errorf("repo.InsertBulkStorage (StorageLocationExists): %w", err)
			}
			if !locationExists {
				return 0, fmt.Errorf("repo.InsertBulkStorage: insert skipped by an unrelated unique constraint")
			}
			continue
		}
		count += int(rowsAffected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("repo.InsertBulkStorage (Commit): %w", err)
	}
	return count, nil
}

func (r *storageRepository) GetAllStorage(ctx context.Context) ([]entity.StorageRead, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeoutReplica)
	defer cancel()

	rows, err := r.dbReplica.QueryContext(ctx, query.GetAllStorage)
	if err != nil {
		return nil, fmt.Errorf("repo.GetAllStorage (QueryContext): %w", err)
	}
	defer rows.Close()

	list := make([]entity.StorageRead, 0)
	for rows.Next() {
		var data entity.StorageRead
		if err := scanStorageRead(rows, &data); err != nil {
			return nil, fmt.Errorf("repo.GetAllStorage (Scan): %w", err)
		}
		list = append(list, data)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repo.GetAllStorage (Rows): %w", err)
	}

	return list, nil
}

func (r *storageRepository) GetStoragePlotData(ctx context.Context, blockID int) (entity.BlockLayout, []entity.StoragePlot, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeoutReplica)
	defer cancel()

	var layout entity.BlockLayout
	err := r.dbReplica.QueryRowContext(ctx, query.GetBlockLayoutDimensionsByID, blockID).Scan(
		&layout.ID,
		&layout.WarehouseID,
		&layout.BlockName,
		&layout.XSum,
		&layout.YSum,
	)
	if err != nil {
		return entity.BlockLayout{}, nil, fmt.Errorf("repo.GetStoragePlotData (GetBlockLayoutDimensionsByID): %w", err)
	}

	rows, err := r.dbReplica.QueryContext(ctx, query.GetStorageByBlockID, blockID)
	if err != nil {
		return entity.BlockLayout{}, nil, fmt.Errorf("repo.GetStoragePlotData (GetStorageByBlockID): %w", err)
	}
	defer rows.Close()

	storages := make([]entity.StoragePlot, 0)
	for rows.Next() {
		var storage entity.StoragePlot
		if err := rows.Scan(
			&storage.UID,
			&storage.Name,
			&storage.WarehouseID,
			&storage.BlockID,
			&storage.StatusID,
			&storage.StatusName,
			&storage.XRow,
			&storage.YRow,
		); err != nil {
			return entity.BlockLayout{}, nil, fmt.Errorf("repo.GetStoragePlotData (Scan): %w", err)
		}
		storages = append(storages, storage)
	}
	if err := rows.Err(); err != nil {
		return entity.BlockLayout{}, nil, fmt.Errorf("repo.GetStoragePlotData (Rows): %w", err)
	}

	return layout, storages, nil
}

func (r *storageRepository) GetStorageByUID(ctx context.Context, uid string) (entity.StorageRead, error) {
	var data entity.StorageRead

	ctx, cancel := context.WithTimeout(ctx, r.timeoutReplica)
	defer cancel()

	err := scanStorageRead(r.dbReplica.QueryRowContext(ctx, query.GetStorageByUID, uid), &data)
	if err != nil {
		return entity.StorageRead{}, fmt.Errorf("repo.GetStorageByUID (Scan): %w", err)
	}

	return data, nil
}

func scanStorageRead(row storageRowScanner, data *entity.StorageRead) error {
	return row.Scan(
		&data.UID,
		&data.Name,
		&data.GoodsUID,
		&data.WarehouseID,
		&data.BlockID,
		&data.StatusID,
		&data.XRow,
		&data.YRow,
		&data.CreatedAt,
		&data.CreatedBy,
		&data.UpdatedAt,
		&data.UpdatedBy,
		&data.StatusName,
	)
}

func (r *storageRepository) UpdateStorageByUID(ctx context.Context, data entity.Storage) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	res, err := r.db.ExecContext(ctx, query.UpdateStorageByUID,
		data.Name,
		data.GoodsUID,
		data.WarehouseID,
		data.BlockID,
		data.Status,
		data.XRow,
		data.YRow,
		r.serviceName,
		data.UID,
	)
	if err != nil {
		return 0, wrapStorageWriteError("repo.UpdateStorageByUID (ExecContext)", err)
	}

	ra, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("repo.UpdateStorageByUID (RowsAffected): %w", err)
	}

	return ra, nil
}

func wrapStorageWriteError(operation string, err error) error {
	var postgresErr *pgconn.PgError
	if errors.As(err, &postgresErr) &&
		postgresErr.Code == "23505" &&
		strings.HasPrefix(postgresErr.ConstraintName, "storage_location_") {
		return fmt.Errorf("%s: %w: %w", operation, ErrStorageLocationConflict, err)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (r *storageRepository) DeleteStorageByUID(ctx context.Context, uid string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	res, err := r.db.ExecContext(ctx, query.DeleteStorageByUID, uid)
	if err != nil {
		return 0, fmt.Errorf("repo.DeleteStorageByUID (ExecContext): %w", err)
	}

	ra, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("repo.DeleteStorageByUID (RowsAffected): %w", err)
	}

	return ra, nil
}

func scanStorage(rows *sql.Rows, data *entity.Storage) error {
	scanned, err := scanStorageRow(rows)
	if err != nil {
		return err
	}
	*data = scanned
	return nil
}

type storageRowScanner interface {
	Scan(dest ...interface{}) error
}

func scanStorageRow(row storageRowScanner) (entity.Storage, error) {
	var data entity.Storage
	err := row.Scan(
		&data.UID,
		&data.Name,
		&data.GoodsUID,
		&data.WarehouseID,
		&data.BlockID,
		&data.Status,
		&data.XRow,
		&data.YRow,
		&data.CreatedAt,
		&data.CreatedBy,
		&data.UpdatedAt,
		&data.UpdatedBy,
	)
	if err != nil {
		return entity.Storage{}, err
	}
	return data, nil
}

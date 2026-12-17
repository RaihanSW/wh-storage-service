package service_test

// =============================================================================
// CONTOH UNIT TEST — StorageService (CRUD di "Storage".storage).
//
// Jalankan:  go test ./app/service/tests/ -run TestStorage -v
// =============================================================================

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"wh-storage-service/app/model/entity"
	"wh-storage-service/app/model/request"
	"wh-storage-service/app/repository"
	"wh-storage-service/app/service"
	"wh-storage-service/config"
)

type stubStorageRepo struct {
	repository.StorageRepositoryInterface

	insertUID        string
	inserted         bool
	insertDataResult entity.Storage
	insertData       entity.Storage
	insertErr        error
	getAllData       []entity.StorageRead
	getAllErr        error
	plotLayout       entity.BlockLayout
	plotData         []entity.StoragePlot
	plotErr          error
	getData          entity.StorageRead
	getErr           error
	updateRows       int64
	updateErr        error
	deleteUID        string
	deleteRows       int64
	deleteErr        error
}

func (s *stubStorageRepo) InsertStorage(ctx context.Context, data entity.Storage) (entity.Storage, bool, error) {
	s.insertData = data
	if s.insertErr != nil {
		return entity.Storage{}, false, s.insertErr
	}
	if s.insertDataResult.UID != "" {
		return s.insertDataResult, s.inserted, nil
	}
	data.UID = s.insertUID
	return data, s.inserted, nil
}

func (s *stubStorageRepo) GetAllStorage(ctx context.Context) ([]entity.StorageRead, error) {
	return s.getAllData, s.getAllErr
}

func (s *stubStorageRepo) GetStoragePlotData(ctx context.Context, blockID int) (entity.BlockLayout, []entity.StoragePlot, error) {
	return s.plotLayout, s.plotData, s.plotErr
}

func (s *stubStorageRepo) GetStorageByUID(ctx context.Context, uid string) (entity.StorageRead, error) {
	return s.getData, s.getErr
}

func (s *stubStorageRepo) UpdateStorageByUID(ctx context.Context, data entity.Storage) (int64, error) {
	return s.updateRows, s.updateErr
}

func (s *stubStorageRepo) DeleteStorageByUID(ctx context.Context, uid string) (int64, error) {
	s.deleteUID = uid
	return s.deleteRows, s.deleteErr
}

func newStorageService(repo *stubStorageRepo) service.StorageServiceInterface {
	return service.NewStorageServiceImpl(&config.ApplicationConfig{ServiceName: "test-service"}, repo)
}

// -----------------------------------------------------------------------------

func TestStorageCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 201, uid dari DB dipasang ke entity", func(t *testing.T) {
		repo := &stubStorageRepo{insertUID: "FEDCBA0987654321", inserted: true}
		svc := newStorageService(repo)
		xRow, yRow := 4, 8

		data, status, err := svc.StorageCreate(ctx, request.StorageRequest{
			Name:        "A-01-01",
			WarehouseID: 1,
			BlockID:     2,
			Status:      1,
			XRow:        &xRow,
			YRow:        &yRow,
		})
		if err != nil || status != http.StatusCreated {
			t.Fatalf("expect 201/nil, got %d/%v", status, err)
		}
		if data.UID != "FEDCBA0987654321" {
			t.Fatalf("expect uid from repo, got %s", data.UID)
		}
		if repo.insertData.Name != "A-01-01" || repo.insertData.WarehouseID != 1 || repo.insertData.BlockID != 2 {
			t.Fatalf("entity not mapped correctly: %+v", repo.insertData)
		}
		if repo.insertData.XRow == nil || *repo.insertData.XRow != xRow || repo.insertData.YRow == nil || *repo.insertData.YRow != yRow {
			t.Fatalf("coordinates were not passed to repository: %+v", repo.insertData)
		}
	})

	t.Run("repo error -> 500", func(t *testing.T) {
		repo := &stubStorageRepo{insertErr: errors.New("db down")}
		svc := newStorageService(repo)

		_, status, err := svc.StorageCreate(ctx, request.StorageRequest{Name: "S1", WarehouseID: 1, BlockID: 1, Status: 1})
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
		}
	})

	t.Run("duplicate location -> 200 and returns existing storage", func(t *testing.T) {
		repo := &stubStorageRepo{
			insertDataResult: entity.Storage{
				UID:         "EXISTING",
				Name:        "Existing",
				WarehouseID: 1,
				BlockID:     2,
				Status:      1,
			},
		}
		svc := newStorageService(repo)

		data, status, err := svc.StorageCreate(ctx, request.StorageRequest{Name: "S1", WarehouseID: 1, BlockID: 2, Status: 1})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if data.UID != "EXISTING" || data.Name != "Existing" {
			t.Fatalf("expected existing storage result, got %+v", data)
		}
	})
}

func TestStorageGetAll(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 200 + list", func(t *testing.T) {
		repo := &stubStorageRepo{getAllData: []entity.StorageRead{
			{UID: "S1", StatusID: 1, StatusName: "Empty"},
			{UID: "S2", StatusID: 2, StatusName: "Occupied"},
		}}
		svc := newStorageService(repo)

		data, status, err := svc.StorageGetAll(ctx)
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if len(data) != 2 {
			t.Fatalf("expect 2 items, got %d", len(data))
		}
		if data[0].StatusID != 1 || data[0].StatusName != "Empty" {
			t.Fatalf("expected status_id and status_name, got %+v", data[0])
		}
		serialized, err := json.Marshal(data[0])
		if err != nil {
			t.Fatalf("marshal storage read entity: %v", err)
		}
		var fields map[string]interface{}
		if err := json.Unmarshal(serialized, &fields); err != nil {
			t.Fatalf("unmarshal storage read entity: %v", err)
		}
		if _, exists := fields["status"]; exists {
			t.Fatalf("response must not contain legacy status field: %s", serialized)
		}
		if fields["status_id"] != float64(1) || fields["status_name"] != "Empty" {
			t.Fatalf("response missing status_id/status_name: %s", serialized)
		}
	})

	t.Run("repo error -> 500", func(t *testing.T) {
		repo := &stubStorageRepo{getAllErr: errors.New("conn lost")}
		svc := newStorageService(repo)

		_, status, err := svc.StorageGetAll(ctx)
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
		}
	})

}

func TestStorageGetPlot(t *testing.T) {
	xSum, ySum := 3, 2
	x1, y1 := 1, 1
	x3, y2 := 3, 2
	repo := &stubStorageRepo{
		plotLayout: entity.BlockLayout{ID: 8, XSum: &xSum, YSum: &ySum},
		plotData: []entity.StoragePlot{
			{UID: "S1", Name: "A-11", WarehouseID: 2, BlockID: 8, StatusID: 1, StatusName: "Empty", XRow: x1, YRow: y1},
			{UID: "S2", Name: "C-32", WarehouseID: 2, BlockID: 8, StatusID: 2, StatusName: "Occupied", XRow: x3, YRow: y2},
		},
	}
	svc := newStorageService(repo)

	matrix, status, err := svc.StorageGetPlot(context.Background(), 8)
	if err != nil || status != http.StatusOK {
		t.Fatalf("expect 200/nil, got %d/%v", status, err)
	}
	if len(matrix) != 3 || len(matrix[0]) != 2 || len(matrix[1]) != 2 || len(matrix[2]) != 2 {
		t.Fatalf("expected 3x2 matrix, got dimensions: %d rows", len(matrix))
	}
	if matrix[0][0].UID != "S1" || matrix[0][0].StatusID != 1 || matrix[0][0].StatusName != "Empty" ||
		matrix[0][0].WarehouseID != 2 || matrix[0][0].BlockID != 8 ||
		matrix[0][0].XRow != 1 || matrix[0][0].YRow != 1 {
		t.Fatalf("unexpected storage at (1,1): %+v", matrix[0][0])
	}
	if matrix[0][1].StatusID != "" || matrix[0][1].StatusName != "Unavailable" ||
		matrix[1][0].StatusName != "Unavailable" || matrix[1][1].StatusName != "Unavailable" {
		t.Fatalf("empty positions should be unavailable: %+v", matrix)
	}
	if matrix[0][1].UID != "" || matrix[0][1].Name != "" ||
		matrix[0][1].WarehouseID != "" || matrix[0][1].BlockID != "" ||
		matrix[0][1].StatusID != "" ||
		matrix[0][1].XRow != 1 || matrix[0][1].YRow != 2 {
		t.Fatalf("unavailable position should include empty storage fields and its coordinates: %+v", matrix[0][1])
	}
	if matrix[2][1].UID != "S2" || matrix[2][1].StatusID != 2 || matrix[2][1].StatusName != "Occupied" {
		t.Fatalf("unexpected storage at (3,2): %+v", matrix[2][1])
	}
}

func TestStorageGetPlotValidationAndNotFound(t *testing.T) {
	t.Run("block id must be positive", func(t *testing.T) {
		svc := newStorageService(&stubStorageRepo{})
		_, status, err := svc.StorageGetPlot(context.Background(), 0)
		if err == nil || status != http.StatusBadRequest {
			t.Fatalf("expect 400/error, got %d/%v", status, err)
		}
	})

	t.Run("unknown block layout -> 404", func(t *testing.T) {
		repo := &stubStorageRepo{plotErr: sql.ErrNoRows}
		svc := newStorageService(repo)
		_, status, err := svc.StorageGetPlot(context.Background(), 99)
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
}

func TestStorageGetByID(t *testing.T) {
	ctx := context.Background()

	t.Run("ketemu -> 200 + data", func(t *testing.T) {
		repo := &stubStorageRepo{getData: entity.StorageRead{
			UID:        "S1",
			Name:       "A-01-01",
			StatusID:   2,
			StatusName: "Occupied",
		}}
		svc := newStorageService(repo)

		data, status, err := svc.StorageGetByID(ctx, "S1")
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if data.UID != "S1" || data.Name != "A-01-01" {
			t.Fatalf("unexpected data: %+v", data)
		}
		if data.StatusID != 2 || data.StatusName != "Occupied" {
			t.Fatalf("expected status_id and status_name, got %+v", data)
		}
	})

	t.Run("ErrNoRows -> 404", func(t *testing.T) {
		repo := &stubStorageRepo{getErr: sql.ErrNoRows}
		svc := newStorageService(repo)

		_, status, err := svc.StorageGetByID(ctx, "NOPE")
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
}

func TestStorageUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 200", func(t *testing.T) {
		repo := &stubStorageRepo{updateRows: 1}
		svc := newStorageService(repo)

		status, err := svc.StorageUpdate(ctx, "S1", request.StorageRequest{Name: "A-01-02", WarehouseID: 1, BlockID: 2, Status: 2})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
	})

	t.Run("rows affected 0 -> 404", func(t *testing.T) {
		repo := &stubStorageRepo{updateRows: 0}
		svc := newStorageService(repo)

		status, err := svc.StorageUpdate(ctx, "NOPE", request.StorageRequest{})
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})

	t.Run("repo error -> 500", func(t *testing.T) {
		repo := &stubStorageRepo{updateErr: errors.New("db down")}
		svc := newStorageService(repo)

		status, err := svc.StorageUpdate(ctx, "S1", request.StorageRequest{})
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
		}
	})

	t.Run("duplicate location -> 409", func(t *testing.T) {
		repo := &stubStorageRepo{updateErr: repository.ErrStorageLocationConflict}
		svc := newStorageService(repo)

		status, err := svc.StorageUpdate(ctx, "S1", request.StorageRequest{})
		if err == nil || status != http.StatusConflict {
			t.Fatalf("expect 409/error, got %d/%v", status, err)
		}
	})
}

func TestStorageDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 200, uid diteruskan ke repo", func(t *testing.T) {
		repo := &stubStorageRepo{deleteRows: 1}
		svc := newStorageService(repo)

		status, err := svc.StorageDelete(ctx, "S1")
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if repo.deleteUID != "S1" {
			t.Fatalf("expect deleted uid S1, got %s", repo.deleteUID)
		}
	})

	t.Run("rows affected 0 -> 404", func(t *testing.T) {
		repo := &stubStorageRepo{deleteRows: 0}
		svc := newStorageService(repo)

		status, err := svc.StorageDelete(ctx, "NOPE")
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
}

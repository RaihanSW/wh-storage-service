package service_test

// =============================================================================
// CONTOH UNIT TEST — BlockLayoutService (CRUD di "Storage".block_layout).
//
// Jalankan:  go test ./app/service/tests/ -run TestBlockLayout -v
// =============================================================================

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"testing"
	"wh-storage-service/app/model/entity"
	"wh-storage-service/app/model/request"
	"wh-storage-service/app/repository"
	"wh-storage-service/app/service"
	"wh-storage-service/config"
	"wh-storage-service/util"
)

type stubBlockLayoutRepo struct {
	repository.BlockLayoutRepositoryInterface

	insertID           int
	insertCalled       bool
	insertData         entity.BlockLayout
	insertDataList     []entity.BlockLayout
	insertErr          error
	getAllData         []entity.BlockLayout
	getAllErr          error
	getByWarehouseID   int
	getByWarehouseData []entity.BlockLayout
	getByWarehouseErr  error
	getData            entity.BlockLayout
	getErr             error
	updateRows         int64
	updateErr          error
	deleteID           int
	deleteRows         int64
	deleteErr          error
}

type stubBlockLayoutStorageRepo struct {
	repository.StorageRepositoryInterface

	insertData []entity.Storage
	insertErr  error
}

func (s *stubBlockLayoutStorageRepo) InsertBulkStorage(ctx context.Context, data []entity.Storage) (int, error) {
	s.insertData = data
	if errors.Is(s.insertErr, repository.ErrStorageLocationConflict) {
		return 0, nil
	}
	if s.insertErr != nil {
		return 0, s.insertErr
	}
	return len(data), nil
}

func (s *stubBlockLayoutRepo) InsertBlockLayout(ctx context.Context, data entity.BlockLayout) (int, error) {
	s.insertCalled = true
	s.insertData = data
	return s.insertID, s.insertErr
}

func (s *stubBlockLayoutRepo) InsertBulkBlockLayouts(ctx context.Context, data []entity.BlockLayout) ([]entity.BlockLayout, error) {
	if s.insertErr != nil {
		return nil, s.insertErr
	}
	for i := range data {
		data[i].ID = i + 1
	}
	s.insertDataList = data
	return data, nil
}

func (s *stubBlockLayoutRepo) GetAllBlockLayout(ctx context.Context) ([]entity.BlockLayout, error) {
	return s.getAllData, s.getAllErr
}

func (s *stubBlockLayoutRepo) GetBlockLayoutByWarehouseId(ctx context.Context, warehouseID int) ([]entity.BlockLayout, error) {
	s.getByWarehouseID = warehouseID
	return s.getByWarehouseData, s.getByWarehouseErr
}

func (s *stubBlockLayoutRepo) GetBlockLayoutByID(ctx context.Context, id int) (entity.BlockLayout, error) {
	return s.getData, s.getErr
}

func (s *stubBlockLayoutRepo) UpdateBlockLayoutByID(ctx context.Context, data entity.BlockLayout) (int64, error) {
	return s.updateRows, s.updateErr
}

func (s *stubBlockLayoutRepo) DeleteBlockLayoutByID(ctx context.Context, id int) (int64, error) {
	s.deleteID = id
	return s.deleteRows, s.deleteErr
}

func newBlockLayoutService(repo *stubBlockLayoutRepo, storageRepo ...*stubBlockLayoutStorageRepo) service.BlockLayoutServiceInterface {
	var storageRepository *stubBlockLayoutStorageRepo
	if len(storageRepo) > 0 {
		storageRepository = storageRepo[0]
	} else {
		storageRepository = &stubBlockLayoutStorageRepo{}
	}
	return service.NewBlockLayoutServiceImpl(&config.ApplicationConfig{ServiceName: "test-service"}, repo, storageRepository)
}

// -----------------------------------------------------------------------------

func TestBlockLayoutCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 201, id dari DB dipasang ke entity", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{insertID: 7}
		svc := newBlockLayoutService(repo)

		data, storageCount, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "A"})
		if err != nil || status != http.StatusCreated {
			t.Fatalf("expect 201/nil, got %d/%v", status, err)
		}
		if storageCount != 0 {
			t.Fatalf("expect no generated storage, got %d", storageCount)
		}
		if data.ID != 7 || data.BlockName != "A" || data.WarehouseID != 1 {
			t.Fatalf("unexpected data: %+v", data)
		}
		if repo.insertData.BlockName != "A" || repo.insertData.WarehouseID != 1 {
			t.Fatalf("entity not mapped correctly: %+v", repo.insertData)
		}
	})

	t.Run("repo error -> 500", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{insertErr: errors.New("db down")}
		svc := newBlockLayoutService(repo)

		_, _, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "X"})
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
		}
	})

	t.Run("negative dimensions are rejected before insert", func(t *testing.T) {
		xSum := -1
		repo := &stubBlockLayoutRepo{}
		svc := newBlockLayoutService(repo)

		_, _, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{
			WarehouseID: 1,
			BlockName:   "X",
			XSum:        &xSum,
		})
		if err == nil || status != http.StatusBadRequest {
			t.Fatalf("expect 400/error, got %d/%v", status, err)
		}
		if repo.insertCalled {
			t.Fatal("block layout insert must not be called for invalid dimensions")
		}
	})

	t.Run("create creates all coordinates and uses alphabetic columns", func(t *testing.T) {
		xSum, ySum := 27, 1
		layoutRepo := &stubBlockLayoutRepo{insertID: 12}
		storageRepo := &stubBlockLayoutStorageRepo{}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		_, count, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{
			WarehouseID: 3,
			BlockName:   "Rack",
			XSum:        &xSum,
			YSum:        &ySum,
		})
		if err != nil || status != http.StatusCreated {
			t.Fatalf("expect 201/nil, got %d/%v", status, err)
		}
		if count != 27 || len(storageRepo.insertData) != 27 {
			t.Fatalf("expect 27 storages, count=%d inserted=%d", count, len(storageRepo.insertData))
		}
		last := storageRepo.insertData[len(storageRepo.insertData)-1]
		if last.Name != "Rack-AA1" || last.XRow == nil || *last.XRow != 27 || last.YRow == nil || *last.YRow != 1 {
			t.Fatalf("unexpected last storage: %+v", last)
		}
		if last.WarehouseID != 3 || last.BlockID != 12 || last.Status != 1 {
			t.Fatalf("unexpected storage attributes: %+v", last)
		}
	})
}

func TestBlockLayoutBulkCreate(t *testing.T) {
	repo := &stubBlockLayoutRepo{}
	svc := newBlockLayoutService(repo)
	xSum, ySum := 12, 8
	requestWarehouseID := 999

	created, err := svc.BlockLayoutBulkCreate(context.Background(), 7, []request.WarehouseBlockLayoutRequest{
		{WarehouseID: &requestWarehouseID, BlockName: "A", XSum: &xSum, YSum: &ySum},
		{BlockName: "B"},
	})
	if err != nil {
		t.Fatalf("expect nil error, got %v", err)
	}
	if len(repo.insertDataList) != 2 {
		t.Fatalf("expect 2 block layouts, got %d", len(repo.insertDataList))
	}
	if len(created) != 2 || created[0].ID != 1 || created[1].ID != 2 {
		t.Fatalf("expected created layouts with repository IDs, got %+v", created)
	}

	for _, layout := range repo.insertDataList {
		if layout.WarehouseID != 7 {
			t.Errorf("expected warehouse_id 7, got %d", layout.WarehouseID)
		}
		if layout.XSum == nil || *layout.XSum != 0 || layout.YSum == nil || *layout.YSum != 0 {
			t.Errorf("expected x_sum and y_sum to be 0, got %+v", layout)
		}
	}
}

func TestWarehouseRequestValidatesNestedBlockLayouts(t *testing.T) {
	validRequest := request.WarehouseRequest{
		Name:         "WH Jakarta",
		Code:         "WHJKT",
		BlockLayouts: []request.WarehouseBlockLayoutRequest{{BlockName: "A"}},
	}
	if _, err := util.ValidateRequest(context.Background(), validRequest); err != nil {
		t.Fatalf("expected block layout without warehouse_id to be valid, got %v", err)
	}

	invalidRequest := validRequest
	invalidRequest.BlockLayouts = []request.WarehouseBlockLayoutRequest{{}}
	if _, err := util.ValidateRequest(context.Background(), invalidRequest); err == nil {
		t.Fatal("expected missing block_name to fail validation")
	}
}

func TestBlockLayoutGetList(t *testing.T) {
	ctx := context.Background()

	t.Run("tanpa warehouse_id -> 200 + semua list", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{getAllData: []entity.BlockLayout{{ID: 1}, {ID: 2}}}
		svc := newBlockLayoutService(repo)

		data, status, err := svc.BlockLayoutGetList(ctx, nil)
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if len(data) != 2 {
			t.Fatalf("expect 2 items, got %d", len(data))
		}
	})

	t.Run("dengan warehouse_id -> memanggil repo berdasarkan warehouse", func(t *testing.T) {
		warehouseID := 7
		repo := &stubBlockLayoutRepo{getByWarehouseData: []entity.BlockLayout{{ID: 1, WarehouseID: warehouseID, WarehouseName: "Gudang A"}}}
		svc := newBlockLayoutService(repo)

		data, status, err := svc.BlockLayoutGetList(ctx, &warehouseID)
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if repo.getByWarehouseID != warehouseID || len(data) != 1 || data[0].WarehouseName != "Gudang A" {
			t.Fatalf("unexpected result/repository call: warehouse_id=%d data=%+v", repo.getByWarehouseID, data)
		}
	})

	t.Run("warehouse_id tidak valid -> 400 tanpa memanggil repo", func(t *testing.T) {
		warehouseID := 0
		repo := &stubBlockLayoutRepo{}
		svc := newBlockLayoutService(repo)

		_, status, err := svc.BlockLayoutGetList(ctx, &warehouseID)
		if err == nil || status != http.StatusBadRequest {
			t.Fatalf("expect 400/error, got %d/%v", status, err)
		}
		if repo.getByWarehouseID != 0 {
			t.Fatalf("repository should not be called for invalid warehouse_id")
		}
	})
}

func TestBlockLayoutGetByID(t *testing.T) {
	ctx := context.Background()

	t.Run("ketemu -> 200 + data", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{getData: entity.BlockLayout{ID: 1, WarehouseID: 1, BlockName: "A"}}
		svc := newBlockLayoutService(repo)

		data, status, err := svc.BlockLayoutGetByID(ctx, 1)
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if data.ID != 1 || data.BlockName != "A" {
			t.Fatalf("unexpected data: %+v", data)
		}
	})

	t.Run("ErrNoRows -> 404", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{getErr: sql.ErrNoRows}
		svc := newBlockLayoutService(repo)

		_, status, err := svc.BlockLayoutGetByID(ctx, 99)
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
}

func TestBlockLayoutUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 200", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{updateRows: 1}
		svc := newBlockLayoutService(repo)

		storageCount, status, err := svc.BlockLayoutUpdate(ctx, 1, request.BlockLayoutRequest{WarehouseID: 2, BlockName: "B"})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if storageCount != 0 {
			t.Fatalf("expect no generated storage, got %d", storageCount)
		}
	})

	t.Run("rows affected 0 -> 404", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{updateRows: 0}
		svc := newBlockLayoutService(repo)

		_, status, err := svc.BlockLayoutUpdate(ctx, 99, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "X"})
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})

	t.Run("only expanded dimension adds storage", func(t *testing.T) {
		oldX, oldY := 2, 2
		newX, newY := 3, 2
		layoutRepo := &stubBlockLayoutRepo{
			getData:    entity.BlockLayout{ID: 5, WarehouseID: 7, BlockName: "A", XSum: &oldX, YSum: &oldY},
			updateRows: 1,
		}
		storageRepo := &stubBlockLayoutStorageRepo{}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		count, status, err := svc.BlockLayoutUpdate(ctx, 5, request.BlockLayoutRequest{
			WarehouseID: 7,
			BlockName:   "A",
			XSum:        &newX,
			YSum:        &newY,
		})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if count != 2 || len(storageRepo.insertData) != 2 {
			t.Fatalf("expect 2 storages for X-only expansion, count=%d inserted=%d", count, len(storageRepo.insertData))
		}
		for _, storage := range storageRepo.insertData {
			if storage.XRow == nil || *storage.XRow != 3 {
				t.Errorf("expected new x_row 3, got %+v", storage.XRow)
			}
		}
	})

	t.Run("Y-only expansion adds storage across existing X rows", func(t *testing.T) {
		oldX, oldY := 2, 2
		newX, newY := 2, 3
		layoutRepo := &stubBlockLayoutRepo{
			getData:    entity.BlockLayout{ID: 5, WarehouseID: 7, BlockName: "A", XSum: &oldX, YSum: &oldY},
			updateRows: 1,
		}
		storageRepo := &stubBlockLayoutStorageRepo{}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		count, status, err := svc.BlockLayoutUpdate(ctx, 5, request.BlockLayoutRequest{
			WarehouseID: 7,
			BlockName:   "A",
			XSum:        &newX,
			YSum:        &newY,
		})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if count != 2 || len(storageRepo.insertData) != 2 {
			t.Fatalf("expect 2 storages for Y-only expansion, count=%d inserted=%d", count, len(storageRepo.insertData))
		}
		for _, storage := range storageRepo.insertData {
			if storage.YRow == nil || *storage.YRow != 3 {
				t.Errorf("expected new y_row 3, got %+v", storage.YRow)
			}
		}
	})

	t.Run("both expanded dimensions add their edges and intersection once", func(t *testing.T) {
		oldX, oldY := 2, 2
		newX, newY := 3, 3
		layoutRepo := &stubBlockLayoutRepo{
			getData:    entity.BlockLayout{ID: 5, WarehouseID: 7, BlockName: "A", XSum: &oldX, YSum: &oldY},
			updateRows: 1,
		}
		storageRepo := &stubBlockLayoutStorageRepo{}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		count, status, err := svc.BlockLayoutUpdate(ctx, 5, request.BlockLayoutRequest{
			WarehouseID: 7,
			BlockName:   "A",
			XSum:        &newX,
			YSum:        &newY,
		})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if count != 5 || len(storageRepo.insertData) != 5 {
			t.Fatalf("expect 5 storages for 3x3 expansion, count=%d inserted=%d", count, len(storageRepo.insertData))
		}
	})

	t.Run("storage repository error is returned", func(t *testing.T) {
		newX, newY := 1, 1
		layoutRepo := &stubBlockLayoutRepo{
			getData:    entity.BlockLayout{ID: 5},
			updateRows: 1,
		}
		storageRepo := &stubBlockLayoutStorageRepo{insertErr: errors.New("storage insert failed")}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		_, status, err := svc.BlockLayoutUpdate(ctx, 5, request.BlockLayoutRequest{
			WarehouseID: 7,
			BlockName:   "A",
			XSum:        &newX,
			YSum:        &newY,
		})
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
		}
	})

	t.Run("duplicate storage location is skipped", func(t *testing.T) {
		newX, newY := 1, 1
		layoutRepo := &stubBlockLayoutRepo{
			getData:    entity.BlockLayout{ID: 5},
			updateRows: 1,
		}
		storageRepo := &stubBlockLayoutStorageRepo{insertErr: repository.ErrStorageLocationConflict}
		svc := newBlockLayoutService(layoutRepo, storageRepo)

		count, status, err := svc.BlockLayoutUpdate(ctx, 5, request.BlockLayoutRequest{
			WarehouseID: 7,
			BlockName:   "A",
			XSum:        &newX,
			YSum:        &newY,
		})
		if err != nil || status != http.StatusOK || count != 0 {
			t.Fatalf("expect 200/no error/zero created, got count=%d status=%d err=%v", count, status, err)
		}
	})
}

func TestBlockLayoutUpdateBulkStorageCoordinates(t *testing.T) {
	tests := []struct {
		name       string
		oldX, oldY int
		newX, newY int
		wantCoords [][2]int
	}{
		{
			name: "create initial 3 by 3 layout",
			newX: 3,
			newY: 3,
			wantCoords: [][2]int{
				{1, 1}, {1, 2}, {1, 3},
				{2, 1}, {2, 2}, {2, 3},
				{3, 1}, {3, 2}, {3, 3},
			},
		},
		{
			name: "increase X only",
			oldX: 3, oldY: 3,
			newX: 4, newY: 3,
			wantCoords: [][2]int{{4, 1}, {4, 2}, {4, 3}},
		},
		{
			name: "increase Y only",
			oldX: 3, oldY: 3,
			newX: 3, newY: 4,
			wantCoords: [][2]int{{1, 4}, {2, 4}, {3, 4}},
		},
		{
			name: "increase X and Y",
			oldX: 3, oldY: 3,
			newX: 4, newY: 4,
			wantCoords: [][2]int{
				{4, 1}, {4, 2}, {4, 3},
				{1, 4}, {2, 4}, {3, 4},
				{4, 4},
			},
		},
		{
			name:       "shrink dimensions",
			oldX:       3,
			oldY:       3,
			newX:       2,
			newY:       2,
			wantCoords: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldX, oldY := tt.oldX, tt.oldY
			newX, newY := tt.newX, tt.newY
			layoutRepo := &stubBlockLayoutRepo{
				getData:    entity.BlockLayout{ID: 5, WarehouseID: 7, BlockName: "A", XSum: &oldX, YSum: &oldY},
				updateRows: 1,
			}
			storageRepo := &stubBlockLayoutStorageRepo{}
			svc := newBlockLayoutService(layoutRepo, storageRepo)

			count, status, err := svc.BlockLayoutUpdate(context.Background(), 5, request.BlockLayoutRequest{
				WarehouseID: 7,
				BlockName:   "A",
				XSum:        &newX,
				YSum:        &newY,
			})
			if err != nil || status != http.StatusOK {
				t.Fatalf("expect 200/nil, got %d/%v", status, err)
			}
			if count != len(tt.wantCoords) || len(storageRepo.insertData) != len(tt.wantCoords) {
				t.Fatalf("expected %d storages, count=%d inserted=%d", len(tt.wantCoords), count, len(storageRepo.insertData))
			}

			for i, want := range tt.wantCoords {
				storage := storageRepo.insertData[i]
				if storage.XRow == nil || storage.YRow == nil || *storage.XRow != want[0] || *storage.YRow != want[1] {
					t.Errorf("storage[%d] coordinates = (%v, %v), want (%d, %d)", i, storage.XRow, storage.YRow, want[0], want[1])
				}
			}
		})
	}
}

func TestBlockLayoutDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 200, id diteruskan ke repo", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{deleteRows: 1}
		svc := newBlockLayoutService(repo)

		status, err := svc.BlockLayoutDelete(ctx, 1)
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
		if repo.deleteID != 1 {
			t.Fatalf("expect deleted id 1, got %d", repo.deleteID)
		}
	})

	t.Run("rows affected 0 -> 404", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{deleteRows: 0}
		svc := newBlockLayoutService(repo)

		status, err := svc.BlockLayoutDelete(ctx, 99)
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
}

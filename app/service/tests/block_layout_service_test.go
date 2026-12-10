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

func (s *stubBlockLayoutRepo) InsertBlockLayout(ctx context.Context, data entity.BlockLayout) (int, error) {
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

func newBlockLayoutService(repo *stubBlockLayoutRepo) service.BlockLayoutServiceInterface {
	return service.NewBlockLayoutServiceImpl(&config.ApplicationConfig{ServiceName: "test-service"}, repo)
}

// -----------------------------------------------------------------------------

func TestBlockLayoutCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("sukses -> 201, id dari DB dipasang ke entity", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{insertID: 7}
		svc := newBlockLayoutService(repo)

		data, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "A"})
		if err != nil || status != http.StatusCreated {
			t.Fatalf("expect 201/nil, got %d/%v", status, err)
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

		_, status, err := svc.BlockLayoutCreate(ctx, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "X"})
		if err == nil || status != http.StatusInternalServerError {
			t.Fatalf("expect 500/error, got %d/%v", status, err)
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

		status, err := svc.BlockLayoutUpdate(ctx, 1, request.BlockLayoutRequest{WarehouseID: 2, BlockName: "B"})
		if err != nil || status != http.StatusOK {
			t.Fatalf("expect 200/nil, got %d/%v", status, err)
		}
	})

	t.Run("rows affected 0 -> 404", func(t *testing.T) {
		repo := &stubBlockLayoutRepo{updateRows: 0}
		svc := newBlockLayoutService(repo)

		status, err := svc.BlockLayoutUpdate(ctx, 99, request.BlockLayoutRequest{WarehouseID: 1, BlockName: "X"})
		if err == nil || status != http.StatusNotFound {
			t.Fatalf("expect 404/error, got %d/%v", status, err)
		}
	})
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

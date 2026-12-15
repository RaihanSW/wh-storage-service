package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"wh-storage-service/app/model/entity"
	"wh-storage-service/app/model/request"
	"wh-storage-service/app/repository"
	"wh-storage-service/config"
)

type blockLayoutServiceImpl struct {
	cfg             *config.ApplicationConfig
	blockLayoutRepo repository.BlockLayoutRepositoryInterface
	storageRepo     repository.StorageRepositoryInterface
}

func NewBlockLayoutServiceImpl(
	cfg *config.ApplicationConfig,
	blockLayoutRepo repository.BlockLayoutRepositoryInterface,
	storageRepo repository.StorageRepositoryInterface) BlockLayoutServiceInterface {

	return &blockLayoutServiceImpl{
		cfg:             cfg,
		blockLayoutRepo: blockLayoutRepo,
		storageRepo:     storageRepo,
	}
}

func (m *blockLayoutServiceImpl) BlockLayoutCreate(ctx context.Context, req request.BlockLayoutRequest) (entity.BlockLayout, int, int, error) {
	if err := validateBlockLayoutDimensions(req.XSum, req.YSum); err != nil {
		return entity.BlockLayout{}, 0, http.StatusBadRequest, err
	}

	data := entity.BlockLayout{
		WarehouseID: req.WarehouseID,
		BlockName:   req.BlockName,
		Floor:       req.Floor,
		XSum:        req.XSum,
		YSum:        req.YSum,
	}

	id, err := m.blockLayoutRepo.InsertBlockLayout(ctx, data)
	if err != nil {
		return entity.BlockLayout{}, 0, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutCreate (InsertBlockLayout): %w", err)
	}

	data.ID = id
	storageCount, err := m.validateAndCreateStorage(ctx, data, 0, 0)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, repository.ErrStorageLocationConflict) {
			status = http.StatusConflict
		}
		return entity.BlockLayout{}, 0, status, fmt.Errorf("uc.BlockLayoutCreate (create storage): %w", err)
	}

	return data, storageCount, http.StatusCreated, nil
}

func (m *blockLayoutServiceImpl) BlockLayoutBulkCreate(ctx context.Context, warehouseID int, reqs []request.WarehouseBlockLayoutRequest) ([]entity.BlockLayout, error) {
	if len(reqs) == 0 {
		return []entity.BlockLayout{}, nil
	}

	data := make([]entity.BlockLayout, 0, len(reqs))
	zero := 0
	for _, req := range reqs {
		data = append(data, entity.BlockLayout{
			WarehouseID: warehouseID,
			BlockName:   req.BlockName,
			Floor:       req.Floor,
			XSum:        &zero,
			YSum:        &zero,
		})
	}

	created, err := m.blockLayoutRepo.InsertBulkBlockLayouts(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("uc.BlockLayoutBulkCreate (InsertBulkBlockLayouts): %w", err)
	}

	return created, nil
}

func (m *blockLayoutServiceImpl) BlockLayoutGetList(ctx context.Context, warehouseID *int) ([]entity.BlockLayout, int, error) {
	if warehouseID != nil {
		if *warehouseID <= 0 {
			return nil, http.StatusBadRequest, fmt.Errorf("uc.BlockLayoutGetList: warehouse_id must be greater than zero")
		}

		data, err := m.blockLayoutRepo.GetBlockLayoutByWarehouseId(ctx, *warehouseID)
		if err != nil {
			return nil, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutGetList (GetBlockLayoutByWarehouseId): %v", err)
		}
		return data, http.StatusOK, nil
	}

	data, err := m.blockLayoutRepo.GetAllBlockLayout(ctx)
	if err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutGetList (GetAllBlockLayout) : %v", err)
	}

	return data, http.StatusOK, nil
}

func (m *blockLayoutServiceImpl) BlockLayoutGetByID(ctx context.Context, id int) (entity.BlockLayout, int, error) {
	data, err := m.blockLayoutRepo.GetBlockLayoutByID(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return entity.BlockLayout{}, http.StatusNotFound, fmt.Errorf("uc.BlockLayoutGetByID : block layout not found")
	case err != nil:
		return entity.BlockLayout{}, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutGetByID (GetBlockLayoutByID) : %v", err)
	}

	return data, http.StatusOK, nil
}

func (m *blockLayoutServiceImpl) BlockLayoutUpdate(ctx context.Context, id int, req request.BlockLayoutRequest) (int, int, error) {
	if err := validateBlockLayoutDimensions(req.XSum, req.YSum); err != nil {
		return 0, http.StatusBadRequest, err
	}

	oldData, err := m.blockLayoutRepo.GetBlockLayoutByID(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, http.StatusNotFound, fmt.Errorf("uc.BlockLayoutUpdate: block layout not found")
	case err != nil:
		return 0, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutUpdate (GetBlockLayoutByID): %w", err)
	}

	resultRows, err := m.blockLayoutRepo.UpdateBlockLayoutByID(ctx, entity.BlockLayout{
		ID:          id,
		WarehouseID: req.WarehouseID,
		BlockName:   req.BlockName,
		Floor:       req.Floor,
		XSum:        req.XSum,
		YSum:        req.YSum,
	})
	if err != nil {
		return 0, http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutUpdate (UpdateBlockLayoutByID): %w", err)
	}
	if resultRows < 1 {
		return 0, http.StatusNotFound, fmt.Errorf("uc.BlockLayoutUpdate: block layout not found")
	}

	updatedData := entity.BlockLayout{
		ID:          id,
		WarehouseID: req.WarehouseID,
		BlockName:   req.BlockName,
		XSum:        req.XSum,
		YSum:        req.YSum,
	}
	storageCount, err := m.validateAndCreateStorage(ctx, updatedData, dimensionValue(oldData.XSum), dimensionValue(oldData.YSum))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, repository.ErrStorageLocationConflict) {
			status = http.StatusConflict
		}
		return 0, status, fmt.Errorf("uc.BlockLayoutUpdate (create storage): %w", err)
	}

	return storageCount, http.StatusOK, nil
}

const emptyStorageStatusID = 1

func validateBlockLayoutDimensions(xSum, ySum *int) error {
	if xSum != nil && *xSum < 0 {
		return fmt.Errorf("x_sum must not be negative")
	}
	if ySum != nil && *ySum < 0 {
		return fmt.Errorf("y_sum must not be negative")
	}
	return nil
}

func dimensionValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func (m *blockLayoutServiceImpl) validateAndCreateStorage(ctx context.Context, layout entity.BlockLayout, oldXSum, oldYSum int) (int, error) {
	newXSum := dimensionValue(layout.XSum)
	newYSum := dimensionValue(layout.YSum)
	if err := validateBlockLayoutDimensions(layout.XSum, layout.YSum); err != nil {
		return 0, err
	}

	totalXRow := newXSum - oldXSum
	if totalXRow < 0 {
		totalXRow = 0
	}
	totalYRow := newYSum - oldYSum
	if totalYRow < 0 {
		totalYRow = 0
	}
	if totalXRow == 0 && totalYRow == 0 {
		return 0, nil
	}

	storages := make([]entity.Storage, 0)
	appendStorage := func(x, y int) {
		xRow, yRow := x, y
		storages = append(storages, entity.Storage{
			Name:        fmt.Sprintf("%s-%s%d", layout.BlockName, columnName(x-1), y),
			WarehouseID: layout.WarehouseID,
			BlockID:     layout.ID,
			Status:      emptyStorageStatusID,
			XRow:        &xRow,
			YRow:        &yRow,
		})
	}

	if totalXRow > 0 {
		for x := oldXSum + 1; x <= newXSum; x++ {
			for y := 1; y <= oldYSum; y++ {
				appendStorage(x, y)
			}
		}
	}
	if totalYRow > 0 {
		for y := oldYSum + 1; y <= newYSum; y++ {
			for x := 1; x <= oldXSum; x++ {
				appendStorage(x, y)
			}
		}
	}
	if totalXRow > 0 && totalYRow > 0 {
		for x := oldXSum + 1; x <= newXSum; x++ {
			for y := oldYSum + 1; y <= newYSum; y++ {
				appendStorage(x, y)
			}
		}
	}

	if len(storages) == 0 {
		return 0, nil
	}
	count, err := m.storageRepo.InsertBulkStorage(ctx, storages)
	if err != nil {
		return 0, fmt.Errorf("InsertBulkStorage: %w", err)
	}
	return count, nil
}

func columnName(x int) string {
	name := ""
	for x++; x > 0; x = (x - 1) / 26 {
		name = string(rune('A'+(x-1)%26)) + name
	}
	return name
}

func (m *blockLayoutServiceImpl) BlockLayoutDelete(ctx context.Context, id int) (int, error) {
	resultRows, err := m.blockLayoutRepo.DeleteBlockLayoutByID(ctx, id)
	if err != nil {
		return http.StatusInternalServerError, fmt.Errorf("uc.BlockLayoutDelete (DeleteBlockLayoutByID) : %v", err)
	}
	if resultRows < 1 {
		return http.StatusNotFound, fmt.Errorf("uc.BlockLayoutDelete : block layout not found")
	}

	return http.StatusOK, nil
}

package service

import (
	"context"
	"wh-storage-service/app/model/entity"
	"wh-storage-service/app/model/request"
)

type BlockLayoutServiceInterface interface {
	BlockLayoutCreate(ctx context.Context, req request.BlockLayoutRequest) (entity.BlockLayout, int, int, error)
	BlockLayoutBulkCreate(ctx context.Context, warehouseID int, reqs []request.WarehouseBlockLayoutRequest) ([]entity.BlockLayout, error)
	BlockLayoutGetList(ctx context.Context, warehouseID *int) ([]entity.BlockLayout, int, error)
	BlockLayoutGetByID(ctx context.Context, id int) (entity.BlockLayout, int, error)
	BlockLayoutUpdate(ctx context.Context, id int, req request.BlockLayoutRequest) (int, int, error)
	BlockLayoutDelete(ctx context.Context, id int) (int, error)
}

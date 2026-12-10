package request

type WarehouseRequest struct {
	Name         string                        `json:"name" validate:"required"`
	Code         string                        `json:"code" validate:"required"`
	Address      *string                       `json:"address"`
	TtlArea      *int                          `json:"ttl_area"`
	BlockLayouts []WarehouseBlockLayoutRequest `json:"block_layouts" validate:"omitempty,dive"`
}

type WarehouseBlockLayoutRequest struct {
	WarehouseID *int    `json:"warehouse_id,omitempty"`
	BlockName   string  `json:"block_name" validate:"required"`
	Floor       *string `json:"floor"`
	XSum        *int    `json:"x_sum"`
	YSum        *int    `json:"y_sum"`
}

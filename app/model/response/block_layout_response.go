package response

import "wh-storage-service/app/model/entity"

type BlockLayoutResponse struct {
	GeneralResponse
	StorageCreatedCount int `json:"storage_created_count,omitempty"`
}

type BlockLayoutDataResponse struct {
	GeneralResponse
	Data                entity.BlockLayout `json:"data,omitempty"`
	StorageCreatedCount int                `json:"storage_created_count,omitempty"`
}

type BlockLayoutGetDataResponse struct {
	GeneralResponse
	Data interface{} `json:"data"`
}

type BlockLayoutListResponse struct {
	GeneralResponse
	Data []entity.BlockLayout `json:"data"`
}

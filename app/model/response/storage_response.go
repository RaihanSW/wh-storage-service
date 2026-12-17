package response

import "wh-storage-service/app/model/entity"

type StorageResponse struct {
	GeneralResponse
}

type StorageDataResponse struct {
	GeneralResponse
	Data entity.Storage `json:"data,omitempty"`
}

type StorageGetDataResponse struct {
	GeneralResponse
	Data interface{} `json:"data"`
}

type StorageReadDataResponse struct {
	GeneralResponse
	Data entity.StorageRead `json:"data"`
}

type StorageListResponse struct {
	GeneralResponse
	Data []entity.StorageRead `json:"data"`
}

type StoragePlotResponse struct {
	GeneralResponse
	Data [][]entity.StoragePlot `json:"data"`
}

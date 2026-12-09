package media

import (
	"context"
	"errors"
	"time"
)

const (
	MaxFileSize          int64 = 10 << 20
	MaxFilesPerUpload          = 5
	MaxUploadRequestSize       = MaxFilesPerUpload*MaxFileSize + (1 << 20)
)

var (
	ErrPhotoNotFound = errors.New("photo not found")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Photo struct {
	ID           int64
	EquipmentID  int64
	StoredName   string
	OriginalName string
	MIMEType     string
	SizeBytes    int64
	IsPrimary    bool
	CreatedAt    time.Time
}

type NewPhoto struct {
	EquipmentID  int64
	StoredName   string
	OriginalName string
	MIMEType     string
	SizeBytes    int64
	CreatedAt    time.Time
}

type Repository interface {
	List(ctx context.Context, equipmentID int64) ([]Photo, error)
	Get(ctx context.Context, id int64) (Photo, error)
	Create(ctx context.Context, photo NewPhoto) (Photo, error)
	Delete(ctx context.Context, equipmentID, photoID int64) (Photo, error)
	SetPrimary(ctx context.Context, equipmentID, photoID int64) error
}

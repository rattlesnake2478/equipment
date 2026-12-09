package media

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Service struct {
	repository Repository
	uploadDir  string
}

func NewService(repository Repository, uploadDir string) *Service {
	return &Service{
		repository: repository,
		uploadDir:  uploadDir,
	}
}

func (s *Service) List(ctx context.Context, equipmentID int64) ([]Photo, error) {
	return s.repository.List(ctx, equipmentID)
}

func (s *Service) UploadMany(
	ctx context.Context,
	equipmentID int64,
	files []*multipart.FileHeader,
) ([]Photo, error) {
	if len(files) == 0 {
		return nil, &ValidationError{Message: "Выберите хотя бы одну фотографию"}
	}
	if len(files) > MaxFilesPerUpload {
		return nil, &ValidationError{
			Message: fmt.Sprintf("За один раз можно загрузить не более %d фотографий", MaxFilesPerUpload),
		}
	}

	photos := make([]Photo, 0, len(files))
	for _, file := range files {
		photo, err := s.uploadOne(ctx, equipmentID, file)
		if err == nil {
			photos = append(photos, photo)
			continue
		}

		// Keep a multi-file upload all-or-nothing when a later file is invalid.
		for _, created := range photos {
			_ = s.Delete(ctx, equipmentID, created.ID)
		}
		return nil, err
	}
	return photos, nil
}

func (s *Service) Delete(ctx context.Context, equipmentID, photoID int64) error {
	photo, err := s.repository.Delete(ctx, equipmentID, photoID)
	if err != nil {
		return err
	}
	if err := os.Remove(s.contentPath(photo.StoredName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove photo file: %w", err)
	}
	return nil
}

func (s *Service) SetPrimary(ctx context.Context, equipmentID, photoID int64) error {
	return s.repository.SetPrimary(ctx, equipmentID, photoID)
}

func (s *Service) Open(ctx context.Context, id int64) (*os.File, Photo, error) {
	photo, err := s.repository.Get(ctx, id)
	if err != nil {
		return nil, Photo{}, err
	}

	file, err := os.Open(s.contentPath(photo.StoredName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, Photo{}, ErrPhotoNotFound
	}
	if err != nil {
		return nil, Photo{}, fmt.Errorf("open photo file: %w", err)
	}
	return file, photo, nil
}

func (s *Service) uploadOne(
	ctx context.Context,
	equipmentID int64,
	header *multipart.FileHeader,
) (Photo, error) {
	source, err := header.Open()
	if err != nil {
		return Photo{}, fmt.Errorf("open uploaded file: %w", err)
	}
	defer source.Close()

	buffer := make([]byte, 512)
	n, err := io.ReadFull(source, buffer)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Photo{}, fmt.Errorf("read uploaded file header: %w", err)
	}
	if n == 0 {
		return Photo{}, &ValidationError{Message: "Загруженный файл пуст"}
	}

	mimeType := http.DetectContentType(buffer[:n])
	extension, ok := imageExtension(mimeType)
	if !ok {
		return Photo{}, &ValidationError{
			Message: "Поддерживаются только фотографии JPEG, PNG, WebP и GIF",
		}
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return Photo{}, fmt.Errorf("rewind uploaded file: %w", err)
	}

	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		return Photo{}, fmt.Errorf("create upload directory: %w", err)
	}

	tempFile, err := os.CreateTemp(s.uploadDir, ".photo-*")
	if err != nil {
		return Photo{}, fmt.Errorf("create temporary photo: %w", err)
	}
	tempPath := tempFile.Name()
	defer func() {
		tempFile.Close()
		_ = os.Remove(tempPath)
	}()

	size, err := io.Copy(tempFile, io.LimitReader(source, MaxFileSize+1))
	if err != nil {
		return Photo{}, fmt.Errorf("save uploaded photo: %w", err)
	}
	if size == 0 {
		return Photo{}, &ValidationError{Message: "Загруженный файл пуст"}
	}
	if size > MaxFileSize {
		return Photo{}, &ValidationError{Message: "Размер каждой фотографии не должен превышать 10 МБ"}
	}
	if err := tempFile.Close(); err != nil {
		return Photo{}, fmt.Errorf("close temporary photo: %w", err)
	}

	storedName, err := randomStoredName(extension)
	if err != nil {
		return Photo{}, err
	}
	finalPath := s.contentPath(storedName)
	if err := os.Rename(tempPath, finalPath); err != nil {
		return Photo{}, fmt.Errorf("store uploaded photo: %w", err)
	}

	createdAt := time.Now().UTC()
	photo, err := s.repository.Create(ctx, NewPhoto{
		EquipmentID:  equipmentID,
		StoredName:   storedName,
		OriginalName: originalName(header.Filename, extension),
		MIMEType:     mimeType,
		SizeBytes:    size,
		CreatedAt:    createdAt,
	})
	if err != nil {
		_ = os.Remove(finalPath)
		return Photo{}, err
	}
	return photo, nil
}

func (s *Service) contentPath(storedName string) string {
	return filepath.Join(s.uploadDir, filepath.Base(storedName))
}

func imageExtension(mimeType string) (string, bool) {
	switch mimeType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	case "image/gif":
		return ".gif", true
	default:
		return "", false
	}
}

func randomStoredName(extension string) (string, error) {
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate photo name: %w", err)
	}
	return hex.EncodeToString(randomBytes) + extension, nil
}

func originalName(name, extension string) string {
	name = strings.TrimSpace(filepath.Base(name))
	name = strings.Map(func(character rune) rune {
		if character < 32 || character == 127 {
			return -1
		}
		return character
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "photo" + extension
	}
	characters := []rune(name)
	if len(characters) > 255 {
		name = string(characters[:255])
	}
	return name
}

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"equipment/internal/media"
)

type PhotoRepository struct {
	db *sql.DB
}

func NewPhotoRepository(db *sql.DB) *PhotoRepository {
	return &PhotoRepository{db: db}
}

func (r *PhotoRepository) List(
	ctx context.Context,
	equipmentID int64,
) ([]media.Photo, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, equipment_id, stored_name, original_name, mime_type,
		       size_bytes, is_primary, created_at
		FROM equipment_photos
		WHERE equipment_id = ?
		ORDER BY is_primary DESC, created_at DESC, id DESC
	`, equipmentID)
	if err != nil {
		return nil, fmt.Errorf("list equipment photos: %w", err)
	}
	defer rows.Close()

	photos := make([]media.Photo, 0)
	for rows.Next() {
		photo, err := scanPhoto(rows)
		if err != nil {
			return nil, fmt.Errorf("scan equipment photo: %w", err)
		}
		photos = append(photos, photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate equipment photos: %w", err)
	}
	return photos, nil
}

func (r *PhotoRepository) Get(ctx context.Context, id int64) (media.Photo, error) {
	photo, err := scanPhoto(r.db.QueryRowContext(ctx, `
		SELECT id, equipment_id, stored_name, original_name, mime_type,
		       size_bytes, is_primary, created_at
		FROM equipment_photos
		WHERE id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return media.Photo{}, media.ErrPhotoNotFound
	}
	if err != nil {
		return media.Photo{}, fmt.Errorf("get equipment photo: %w", err)
	}
	return photo, nil
}

func (r *PhotoRepository) Create(
	ctx context.Context,
	input media.NewPhoto,
) (media.Photo, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return media.Photo{}, fmt.Errorf("begin create photo: %w", err)
	}
	defer tx.Rollback()

	var photoCount int
	if err := tx.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM equipment_photos WHERE equipment_id = ?",
		input.EquipmentID,
	).Scan(&photoCount); err != nil {
		return media.Photo{}, fmt.Errorf("count equipment photos: %w", err)
	}

	isPrimary := photoCount == 0
	result, err := tx.ExecContext(ctx, `
		INSERT INTO equipment_photos(
			equipment_id,
			stored_name,
			original_name,
			mime_type,
			size_bytes,
			is_primary,
			created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?)
	`,
		input.EquipmentID,
		input.StoredName,
		input.OriginalName,
		input.MIMEType,
		input.SizeBytes,
		isPrimary,
		formatTime(input.CreatedAt),
	)
	if err != nil {
		return media.Photo{}, fmt.Errorf("insert equipment photo: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return media.Photo{}, fmt.Errorf("get equipment photo id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return media.Photo{}, fmt.Errorf("commit equipment photo: %w", err)
	}

	return media.Photo{
		ID:           id,
		EquipmentID:  input.EquipmentID,
		StoredName:   input.StoredName,
		OriginalName: input.OriginalName,
		MIMEType:     input.MIMEType,
		SizeBytes:    input.SizeBytes,
		IsPrimary:    isPrimary,
		CreatedAt:    input.CreatedAt,
	}, nil
}

func (r *PhotoRepository) Delete(
	ctx context.Context,
	equipmentID, photoID int64,
) (media.Photo, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return media.Photo{}, fmt.Errorf("begin delete photo: %w", err)
	}
	defer tx.Rollback()

	photo, err := scanPhoto(tx.QueryRowContext(ctx, `
		SELECT id, equipment_id, stored_name, original_name, mime_type,
		       size_bytes, is_primary, created_at
		FROM equipment_photos
		WHERE id = ? AND equipment_id = ?
	`, photoID, equipmentID))
	if errors.Is(err, sql.ErrNoRows) {
		return media.Photo{}, media.ErrPhotoNotFound
	}
	if err != nil {
		return media.Photo{}, fmt.Errorf("get photo before delete: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		"DELETE FROM equipment_photos WHERE id = ? AND equipment_id = ?",
		photoID,
		equipmentID,
	); err != nil {
		return media.Photo{}, fmt.Errorf("delete equipment photo: %w", err)
	}

	if photo.IsPrimary {
		if _, err := tx.ExecContext(ctx, `
			UPDATE equipment_photos
			SET is_primary = 1
			WHERE id = (
				SELECT id
				FROM equipment_photos
				WHERE equipment_id = ?
				ORDER BY created_at ASC, id ASC
				LIMIT 1
			)
		`, equipmentID); err != nil {
			return media.Photo{}, fmt.Errorf("promote next equipment photo: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return media.Photo{}, fmt.Errorf("commit delete photo: %w", err)
	}
	return photo, nil
}

func (r *PhotoRepository) SetPrimary(
	ctx context.Context,
	equipmentID, photoID int64,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin set primary photo: %w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM equipment_photos
			WHERE id = ? AND equipment_id = ?
		)
	`, photoID, equipmentID).Scan(&exists); err != nil {
		return fmt.Errorf("check equipment photo: %w", err)
	}
	if exists == 0 {
		return media.ErrPhotoNotFound
	}

	if _, err := tx.ExecContext(
		ctx,
		"UPDATE equipment_photos SET is_primary = 0 WHERE equipment_id = ?",
		equipmentID,
	); err != nil {
		return fmt.Errorf("clear primary equipment photo: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE equipment_photos
		SET is_primary = 1
		WHERE id = ? AND equipment_id = ?
	`, photoID, equipmentID); err != nil {
		return fmt.Errorf("set primary equipment photo: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit primary equipment photo: %w", err)
	}
	return nil
}

func scanPhoto(row rowScanner) (media.Photo, error) {
	var photo media.Photo
	var isPrimary int
	var createdAt string
	err := row.Scan(
		&photo.ID,
		&photo.EquipmentID,
		&photo.StoredName,
		&photo.OriginalName,
		&photo.MIMEType,
		&photo.SizeBytes,
		&isPrimary,
		&createdAt,
	)
	if err != nil {
		return media.Photo{}, err
	}

	photo.IsPrimary = isPrimary == 1
	photo.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return media.Photo{}, fmt.Errorf("parse photo created_at: %w", err)
	}
	return photo, nil
}

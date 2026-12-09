ALTER TABLE equipment_photos
    ADD COLUMN is_primary INTEGER NOT NULL DEFAULT 0
    CHECK (is_primary IN (0, 1));

UPDATE equipment_photos
SET is_primary = 1
WHERE id IN (
    SELECT MIN(id)
    FROM equipment_photos
    GROUP BY equipment_id
);

CREATE UNIQUE INDEX idx_equipment_photo_primary
    ON equipment_photos(equipment_id)
    WHERE is_primary = 1;

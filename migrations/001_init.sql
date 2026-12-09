CREATE TABLE locations (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE employees (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    full_name  TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE equipment (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    name             TEXT NOT NULL,
    model            TEXT NOT NULL,
    inventory_number TEXT NOT NULL COLLATE NOCASE UNIQUE,
    location_id      INTEGER NOT NULL REFERENCES locations(id),
    employee_id      INTEGER NOT NULL REFERENCES employees(id),
    status           TEXT NOT NULL CHECK (
        status IN ('operational', 'faulty', 'under_repair')
    ),
    condition_note   TEXT NOT NULL DEFAULT '',
    search_text      TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX idx_equipment_status ON equipment(status);
CREATE INDEX idx_equipment_location ON equipment(location_id);
CREATE INDEX idx_equipment_employee ON equipment(employee_id);
CREATE INDEX idx_equipment_updated_at ON equipment(updated_at DESC);

CREATE TABLE equipment_condition_history (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    equipment_id   INTEGER NOT NULL REFERENCES equipment(id) ON DELETE CASCADE,
    status         TEXT NOT NULL CHECK (
        status IN ('operational', 'faulty', 'under_repair')
    ),
    condition_note TEXT NOT NULL DEFAULT '',
    recorded_at    TEXT NOT NULL
);

CREATE INDEX idx_condition_history_equipment
    ON equipment_condition_history(equipment_id, recorded_at DESC);

CREATE TABLE equipment_photos (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    equipment_id  INTEGER NOT NULL REFERENCES equipment(id) ON DELETE CASCADE,
    stored_name   TEXT NOT NULL UNIQUE,
    original_name TEXT NOT NULL,
    mime_type     TEXT NOT NULL,
    size_bytes    INTEGER NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE INDEX idx_equipment_photos_equipment
    ON equipment_photos(equipment_id);

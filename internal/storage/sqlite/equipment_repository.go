package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"equipment/internal/equipment"
)

type EquipmentRepository struct {
	db *sql.DB
}

func NewEquipmentRepository(db *sql.DB) *EquipmentRepository {
	return &EquipmentRepository{db: db}
}

const equipmentColumns = `
	e.id,
	e.name,
	e.model,
	e.inventory_number,
	e.location_id,
	l.name,
	e.employee_id,
	emp.full_name,
	e.status,
	e.condition_note,
	e.created_at,
	e.updated_at
`

func (r *EquipmentRepository) List(
	ctx context.Context,
	filter equipment.Filter,
) ([]equipment.Equipment, error) {
	query := `
		SELECT ` + equipmentColumns + `
		FROM equipment e
		JOIN locations l ON l.id = e.location_id
		JOIN employees emp ON emp.id = e.employee_id
		WHERE 1 = 1
	`
	args := make([]any, 0, 3)

	if filter.Query != "" {
		query += " AND e.search_text LIKE ? ESCAPE '\\'"
		args = append(args, "%"+escapeLike(strings.ToLower(filter.Query))+"%")
	}
	if filter.Status != "" {
		query += " AND e.status = ?"
		args = append(args, string(filter.Status))
	}

	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query += " ORDER BY e.updated_at DESC, e.id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list equipment: %w", err)
	}
	defer rows.Close()

	items := make([]equipment.Equipment, 0)
	for rows.Next() {
		item, err := scanEquipment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan equipment: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate equipment: %w", err)
	}
	return items, nil
}

func (r *EquipmentRepository) Get(
	ctx context.Context,
	id int64,
) (equipment.Equipment, error) {
	item, err := scanEquipment(r.db.QueryRowContext(ctx, `
		SELECT `+equipmentColumns+`
		FROM equipment e
		JOIN locations l ON l.id = e.location_id
		JOIN employees emp ON emp.id = e.employee_id
		WHERE e.id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return equipment.Equipment{}, equipment.ErrNotFound
	}
	if err != nil {
		return equipment.Equipment{}, fmt.Errorf("get equipment: %w", err)
	}
	return item, nil
}

func (r *EquipmentRepository) Create(
	ctx context.Context,
	input equipment.Input,
) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin create equipment: %w", err)
	}
	defer tx.Rollback()

	taken, err := inventoryNumberTaken(ctx, tx, input.InventoryNumber, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, equipment.ErrInventoryNumberExists
	}

	now := time.Now().UTC()
	locationID, err := getOrCreateLocation(ctx, tx, input.LocationName, now)
	if err != nil {
		return 0, err
	}
	employeeID, err := getOrCreateEmployee(ctx, tx, input.EmployeeName, now)
	if err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO equipment(
			name,
			model,
			inventory_number,
			location_id,
			employee_id,
			status,
			condition_note,
			search_text,
			created_at,
			updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		input.Name,
		input.Model,
		input.InventoryNumber,
		locationID,
		employeeID,
		string(input.Status),
		input.ConditionNote,
		searchText(input, input.LocationName, input.EmployeeName),
		formatTime(now),
		formatTime(now),
	)
	if err != nil {
		return 0, fmt.Errorf("insert equipment: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get equipment id: %w", err)
	}
	if err := insertConditionSnapshot(ctx, tx, id, input.Status, input.ConditionNote, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit create equipment: %w", err)
	}
	return id, nil
}

func (r *EquipmentRepository) Update(
	ctx context.Context,
	id int64,
	input equipment.Input,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update equipment: %w", err)
	}
	defer tx.Rollback()

	var oldStatus equipment.Status
	var oldNote string
	err = tx.QueryRowContext(
		ctx,
		"SELECT status, condition_note FROM equipment WHERE id = ?",
		id,
	).Scan(&oldStatus, &oldNote)
	if errors.Is(err, sql.ErrNoRows) {
		return equipment.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get equipment before update: %w", err)
	}

	taken, err := inventoryNumberTaken(ctx, tx, input.InventoryNumber, id)
	if err != nil {
		return err
	}
	if taken {
		return equipment.ErrInventoryNumberExists
	}

	now := time.Now().UTC()
	locationID, err := getOrCreateLocation(ctx, tx, input.LocationName, now)
	if err != nil {
		return err
	}
	employeeID, err := getOrCreateEmployee(ctx, tx, input.EmployeeName, now)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE equipment SET
			name = ?,
			model = ?,
			inventory_number = ?,
			location_id = ?,
			employee_id = ?,
			status = ?,
			condition_note = ?,
			search_text = ?,
			updated_at = ?
		WHERE id = ?
	`,
		input.Name,
		input.Model,
		input.InventoryNumber,
		locationID,
		employeeID,
		string(input.Status),
		input.ConditionNote,
		searchText(input, input.LocationName, input.EmployeeName),
		formatTime(now),
		id,
	)
	if err != nil {
		return fmt.Errorf("update equipment: %w", err)
	}

	if oldStatus != input.Status || oldNote != input.ConditionNote {
		if err := insertConditionSnapshot(ctx, tx, id, input.Status, input.ConditionNote, now); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update equipment: %w", err)
	}
	return nil
}

func (r *EquipmentRepository) Counters(
	ctx context.Context,
) (equipment.Counters, error) {
	var counters equipment.Counters
	err := r.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0)
		FROM equipment
	`,
		string(equipment.StatusOperational),
		string(equipment.StatusFaulty),
		string(equipment.StatusUnderRepair),
	).Scan(
		&counters.Total,
		&counters.Operational,
		&counters.Faulty,
		&counters.UnderRepair,
	)
	if err != nil {
		return equipment.Counters{}, fmt.Errorf("count equipment: %w", err)
	}
	return counters, nil
}

func (r *EquipmentRepository) ConditionHistory(
	ctx context.Context,
	equipmentID int64,
) ([]equipment.ConditionSnapshot, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, equipment_id, status, condition_note, recorded_at
		FROM equipment_condition_history
		WHERE equipment_id = ?
		ORDER BY recorded_at DESC, id DESC
	`, equipmentID)
	if err != nil {
		return nil, fmt.Errorf("get equipment condition history: %w", err)
	}
	defer rows.Close()

	items := make([]equipment.ConditionSnapshot, 0)
	for rows.Next() {
		var item equipment.ConditionSnapshot
		var status string
		var recordedAt string
		if err := rows.Scan(
			&item.ID,
			&item.EquipmentID,
			&status,
			&item.ConditionNote,
			&recordedAt,
		); err != nil {
			return nil, fmt.Errorf("scan condition history: %w", err)
		}
		item.Status = equipment.Status(status)
		item.RecordedAt, err = parseTime(recordedAt)
		if err != nil {
			return nil, fmt.Errorf("parse condition history time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate condition history: %w", err)
	}
	return items, nil
}

func (r *EquipmentRepository) Suggestions(
	ctx context.Context,
) (equipment.Suggestions, error) {
	suggestions := equipment.Suggestions{}

	locationRows, err := r.db.QueryContext(ctx, "SELECT name FROM locations ORDER BY name")
	if err != nil {
		return suggestions, fmt.Errorf("get location suggestions: %w", err)
	}
	for locationRows.Next() {
		var name string
		if err := locationRows.Scan(&name); err != nil {
			locationRows.Close()
			return suggestions, fmt.Errorf("scan location suggestion: %w", err)
		}
		suggestions.Locations = append(suggestions.Locations, name)
	}
	if err := locationRows.Err(); err != nil {
		locationRows.Close()
		return suggestions, fmt.Errorf("iterate location suggestions: %w", err)
	}
	if err := locationRows.Close(); err != nil {
		return suggestions, fmt.Errorf("close location suggestions: %w", err)
	}

	employeeRows, err := r.db.QueryContext(ctx, "SELECT full_name FROM employees ORDER BY full_name")
	if err != nil {
		return suggestions, fmt.Errorf("get employee suggestions: %w", err)
	}
	for employeeRows.Next() {
		var name string
		if err := employeeRows.Scan(&name); err != nil {
			employeeRows.Close()
			return suggestions, fmt.Errorf("scan employee suggestion: %w", err)
		}
		suggestions.Employees = append(suggestions.Employees, name)
	}
	if err := employeeRows.Err(); err != nil {
		employeeRows.Close()
		return suggestions, fmt.Errorf("iterate employee suggestions: %w", err)
	}
	if err := employeeRows.Close(); err != nil {
		return suggestions, fmt.Errorf("close employee suggestions: %w", err)
	}

	return suggestions, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEquipment(row rowScanner) (equipment.Equipment, error) {
	var item equipment.Equipment
	var status string
	var createdAt string
	var updatedAt string

	err := row.Scan(
		&item.ID,
		&item.Name,
		&item.Model,
		&item.InventoryNumber,
		&item.LocationID,
		&item.LocationName,
		&item.EmployeeID,
		&item.EmployeeName,
		&status,
		&item.ConditionNote,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return equipment.Equipment{}, err
	}

	item.Status = equipment.Status(status)
	item.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return equipment.Equipment{}, err
	}
	item.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return equipment.Equipment{}, err
	}
	return item, nil
}

func getOrCreateLocation(
	ctx context.Context,
	tx *sql.Tx,
	name string,
	now time.Time,
) (int64, error) {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO locations(name, created_at)
		VALUES (?, ?)
		ON CONFLICT(name) DO NOTHING
	`, name, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("create location: %w", err)
	}

	var id int64
	err = tx.QueryRowContext(
		ctx,
		"SELECT id FROM locations WHERE name = ? COLLATE NOCASE",
		name,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("resolve location: %w", err)
	}
	return id, nil
}

func getOrCreateEmployee(
	ctx context.Context,
	tx *sql.Tx,
	name string,
	now time.Time,
) (int64, error) {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO employees(full_name, created_at)
		VALUES (?, ?)
		ON CONFLICT(full_name) DO NOTHING
	`, name, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("create employee: %w", err)
	}

	var id int64
	err = tx.QueryRowContext(
		ctx,
		"SELECT id FROM employees WHERE full_name = ? COLLATE NOCASE",
		name,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("resolve employee: %w", err)
	}
	return id, nil
}

func inventoryNumberTaken(
	ctx context.Context,
	tx *sql.Tx,
	inventoryNumber string,
	exceptID int64,
) (bool, error) {
	var exists int
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM equipment
			WHERE inventory_number = ? COLLATE NOCASE
			  AND id <> ?
		)
	`, inventoryNumber, exceptID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check inventory number: %w", err)
	}
	return exists != 0, nil
}

func insertConditionSnapshot(
	ctx context.Context,
	tx *sql.Tx,
	equipmentID int64,
	status equipment.Status,
	note string,
	now time.Time,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO equipment_condition_history(
			equipment_id,
			status,
			condition_note,
			recorded_at
		) VALUES (?, ?, ?, ?)
	`, equipmentID, string(status), note, formatTime(now))
	if err != nil {
		return fmt.Errorf("insert equipment condition history: %w", err)
	}
	return nil
}

func searchText(input equipment.Input, location, employee string) string {
	return strings.ToLower(strings.Join([]string{
		input.Name,
		input.Model,
		input.InventoryNumber,
		location,
		employee,
		input.ConditionNote,
	}, "\n"))
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(value)
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

package equipment

import (
	"context"
	"time"
)

type Status string

const (
	StatusOperational Status = "operational"
	StatusFaulty      Status = "faulty"
	StatusUnderRepair Status = "under_repair"
)

var Statuses = []Status{
	StatusOperational,
	StatusFaulty,
	StatusUnderRepair,
}

func ParseStatus(value string) (Status, bool) {
	status := Status(value)
	for _, candidate := range Statuses {
		if status == candidate {
			return status, true
		}
	}
	return "", false
}

type Equipment struct {
	ID              int64
	Name            string
	Model           string
	InventoryNumber string
	LocationID      int64
	LocationName    string
	EmployeeID      int64
	EmployeeName    string
	Status          Status
	ConditionNote   string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Input struct {
	Name            string
	Model           string
	InventoryNumber string
	LocationName    string
	EmployeeName    string
	Status          Status
	ConditionNote   string
}

type Filter struct {
	Query  string
	Status Status
	Limit  int
}

type Counters struct {
	Total       int
	Operational int
	Faulty      int
	UnderRepair int
}

type ConditionSnapshot struct {
	ID            int64
	EquipmentID   int64
	Status        Status
	ConditionNote string
	RecordedAt    time.Time
}

type Suggestions struct {
	Locations []string
	Employees []string
}

type Repository interface {
	List(ctx context.Context, filter Filter) ([]Equipment, error)
	Get(ctx context.Context, id int64) (Equipment, error)
	Create(ctx context.Context, input Input) (int64, error)
	Update(ctx context.Context, id int64, input Input) error
	Counters(ctx context.Context) (Counters, error)
	ConditionHistory(ctx context.Context, equipmentID int64) ([]ConditionSnapshot, error)
	Suggestions(ctx context.Context) (Suggestions, error)
}

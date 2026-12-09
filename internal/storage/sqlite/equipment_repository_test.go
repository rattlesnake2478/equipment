package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"equipment/internal/equipment"
	"equipment/internal/storage/sqlite"
)

func TestEquipmentLifecycle(t *testing.T) {
	t.Parallel()

	databasePath := filepath.Join(t.TempDir(), "equipment.db")
	service := openService(t, databasePath)
	ctx := context.Background()

	id, err := service.Create(ctx, equipment.Input{
		Name:            "Ледогенератор",
		Model:           "IcePro 500",
		InventoryNumber: "inv-001",
		LocationName:    "Бассейн",
		EmployeeName:    "Иван Петров",
		Status:          equipment.StatusOperational,
		ConditionNote:   "Введён в эксплуатацию",
	})
	if err != nil {
		t.Fatalf("create equipment: %v", err)
	}

	item, err := service.Get(ctx, id)
	if err != nil {
		t.Fatalf("get equipment: %v", err)
	}
	if item.InventoryNumber != "INV-001" {
		t.Fatalf("inventory number = %q, want INV-001", item.InventoryNumber)
	}
	if item.Status != equipment.StatusOperational {
		t.Fatalf("status = %q, want operational", item.Status)
	}

	counters, err := service.Counters(ctx)
	if err != nil {
		t.Fatalf("get counters: %v", err)
	}
	if counters.Total != 1 || counters.Operational != 1 {
		t.Fatalf("counters = %+v, want one operational item", counters)
	}

	history, err := service.ConditionHistory(ctx, id)
	if err != nil {
		t.Fatalf("get initial history: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("initial history length = %d, want 1", len(history))
	}

	if err := service.Update(ctx, id, equipment.Input{
		Name:            "Ледогенератор",
		Model:           "IcePro 500",
		InventoryNumber: "INV-001",
		LocationName:    "Бассейн",
		EmployeeName:    "Иван Петров",
		Status:          equipment.StatusUnderRepair,
		ConditionNote:   "Не запускается компрессор",
	}); err != nil {
		t.Fatalf("update equipment: %v", err)
	}

	counters, err = service.Counters(ctx)
	if err != nil {
		t.Fatalf("get updated counters: %v", err)
	}
	if counters.UnderRepair != 1 || counters.Operational != 0 {
		t.Fatalf("counters = %+v, want one item under repair", counters)
	}

	history, err = service.ConditionHistory(ctx, id)
	if err != nil {
		t.Fatalf("get updated history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("updated history length = %d, want 2", len(history))
	}
	if history[0].ConditionNote != "Не запускается компрессор" {
		t.Fatalf("latest history note = %q", history[0].ConditionNote)
	}

	if err := service.Update(ctx, id, equipment.Input{
		Name:            "Ледогенератор для бассейна",
		Model:           "IcePro 500",
		InventoryNumber: "INV-001",
		LocationName:    "Бассейн",
		EmployeeName:    "Иван Петров",
		Status:          equipment.StatusUnderRepair,
		ConditionNote:   "Не запускается компрессор",
	}); err != nil {
		t.Fatalf("update equipment name: %v", err)
	}
	history, err = service.ConditionHistory(ctx, id)
	if err != nil {
		t.Fatalf("get history after name update: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history length after name update = %d, want 2", len(history))
	}

	results, err := service.List(ctx, equipment.Filter{Query: "ЛЕДОГЕНЕРАТОР"})
	if err != nil {
		t.Fatalf("search equipment: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("search result count = %d, want 1", len(results))
	}

	results, err = service.List(ctx, equipment.Filter{Status: equipment.StatusUnderRepair})
	if err != nil {
		t.Fatalf("filter equipment: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("filter result count = %d, want 1", len(results))
	}
}

func TestEquipmentValidationAndPersistence(t *testing.T) {
	t.Parallel()

	databasePath := filepath.Join(t.TempDir(), "equipment.db")
	service := openService(t, databasePath)
	ctx := context.Background()

	_, err := service.Create(ctx, equipment.Input{
		Name:   "   ",
		Status: equipment.StatusOperational,
	})
	var validation equipment.ValidationErrors
	if !errors.As(err, &validation) {
		t.Fatalf("create invalid equipment error = %v, want validation error", err)
	}
	if validation["name"] == "" {
		t.Fatal("name validation error is missing")
	}

	input := equipment.Input{
		Name:            "Насос",
		Model:           "P-200",
		InventoryNumber: "PMP-42",
		LocationName:    "Насосная станция",
		EmployeeName:    "Анна Смирнова",
		Status:          equipment.StatusFaulty,
		ConditionNote:   "Течёт соединение",
	}
	id, err := service.Create(ctx, input)
	if err != nil {
		t.Fatalf("create first equipment: %v", err)
	}

	input.InventoryNumber = "PMP-42"
	_, err = service.Create(ctx, input)
	if !errors.Is(err, equipment.ErrInventoryNumberExists) {
		t.Fatalf("duplicate inventory error = %v", err)
	}

	reopened := openService(t, databasePath)
	item, err := reopened.Get(ctx, id)
	if err != nil {
		t.Fatalf("get persisted equipment: %v", err)
	}
	if item.ConditionNote != "Течёт соединение" || item.Status != equipment.StatusFaulty {
		t.Fatalf("persisted item = %+v", item)
	}
}

func openService(t *testing.T, path string) *equipment.Service {
	t.Helper()

	ctx := context.Background()
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	return equipment.NewService(sqlite.NewEquipmentRepository(db))
}

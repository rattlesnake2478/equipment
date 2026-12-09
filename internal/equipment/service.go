package equipment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var (
	ErrNotFound              = errors.New("equipment not found")
	ErrInventoryNumberExists = errors.New("inventory number already exists")
)

type ValidationErrors map[string]string

func (e ValidationErrors) Error() string {
	return "equipment validation failed"
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, filter Filter) ([]Equipment, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Status != "" {
		if _, ok := ParseStatus(string(filter.Status)); !ok {
			filter.Status = ""
		}
	}
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	return s.repository.List(ctx, filter)
}

func (s *Service) Get(ctx context.Context, id int64) (Equipment, error) {
	return s.repository.Get(ctx, id)
}

func (s *Service) Counters(ctx context.Context) (Counters, error) {
	return s.repository.Counters(ctx)
}

func (s *Service) ConditionHistory(ctx context.Context, equipmentID int64) ([]ConditionSnapshot, error) {
	return s.repository.ConditionHistory(ctx, equipmentID)
}

func (s *Service) Suggestions(ctx context.Context) (Suggestions, error) {
	return s.repository.Suggestions(ctx)
}

func (s *Service) Create(ctx context.Context, input Input) (int64, error) {
	normalized, err := normalizeInput(input)
	if err != nil {
		return 0, err
	}
	return s.repository.Create(ctx, normalized)
}

func (s *Service) Update(ctx context.Context, id int64, input Input) error {
	normalized, err := normalizeInput(input)
	if err != nil {
		return err
	}
	return s.repository.Update(ctx, id, normalized)
}

func normalizeInput(input Input) (Input, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Model = strings.TrimSpace(input.Model)
	input.InventoryNumber = strings.ToUpper(strings.TrimSpace(input.InventoryNumber))
	input.LocationName = strings.TrimSpace(input.LocationName)
	input.EmployeeName = strings.TrimSpace(input.EmployeeName)
	input.ConditionNote = strings.TrimSpace(input.ConditionNote)

	fields := ValidationErrors{}
	requireMax(fields, "name", input.Name, "Название", 200)
	requireMax(fields, "model", input.Model, "Модель", 200)
	requireMax(fields, "inventory_number", input.InventoryNumber, "Инвентарный номер", 100)
	requireMax(fields, "location_name", input.LocationName, "Местонахождение", 200)
	requireMax(fields, "employee_name", input.EmployeeName, "Ответственный сотрудник", 200)

	if _, ok := ParseStatus(string(input.Status)); !ok {
		fields["status"] = "Выберите техническое состояние"
	}
	if utf8.RuneCountInString(input.ConditionNote) > 2000 {
		fields["condition_note"] = "Описание состояния не должно превышать 2000 символов"
	}

	if len(fields) > 0 {
		return Input{}, fields
	}
	return input, nil
}

func requireMax(fields ValidationErrors, key, value, label string, max int) {
	if value == "" {
		fields[key] = fmt.Sprintf("Поле «%s» обязательно", label)
		return
	}
	if utf8.RuneCountInString(value) > max {
		fields[key] = fmt.Sprintf("Поле «%s» не должно превышать %d символов", label, max)
	}
}

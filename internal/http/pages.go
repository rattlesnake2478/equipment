package httpserver

import (
	"errors"
	nethttp "net/http"

	"equipment/internal/equipment"
	"equipment/internal/media"
	"equipment/internal/view"
)

type dashboardPage struct {
	view.Page
	Counters equipment.Counters
	Recent   []equipment.Equipment
}

type equipmentListPage struct {
	view.Page
	Items          []equipment.Equipment
	Count          int
	Query          string
	SelectedStatus string
	StatusOptions  []view.StatusOption
}

type equipmentForm struct {
	Name            string
	Model           string
	InventoryNumber string
	LocationName    string
	EmployeeName    string
	Status          string
	ConditionNote   string
}

type equipmentFormPage struct {
	view.Page
	Action        string
	Editing       bool
	Form          equipmentForm
	Errors        map[string]string
	Suggestions   equipment.Suggestions
	StatusOptions []view.StatusOption
}

type equipmentDetailPage struct {
	view.Page
	Equipment  equipment.Equipment
	History    []equipment.ConditionSnapshot
	Photos     []media.Photo
	PhotoError string
}

type errorPage struct {
	view.Page
	Code    int
	Heading string
	Message string
}

func formFromEquipment(item equipment.Equipment) equipmentForm {
	return equipmentForm{
		Name:            item.Name,
		Model:           item.Model,
		InventoryNumber: item.InventoryNumber,
		LocationName:    item.LocationName,
		EmployeeName:    item.EmployeeName,
		Status:          string(item.Status),
		ConditionNote:   item.ConditionNote,
	}
}

func formFromInput(input equipment.Input) equipmentForm {
	return equipmentForm{
		Name:            input.Name,
		Model:           input.Model,
		InventoryNumber: input.InventoryNumber,
		LocationName:    input.LocationName,
		EmployeeName:    input.EmployeeName,
		Status:          string(input.Status),
		ConditionNote:   input.ConditionNote,
	}
}

func formErrorFields(err error) (map[string]string, int) {
	var validation equipment.ValidationErrors
	if errors.As(err, &validation) {
		return validation, nethttp.StatusUnprocessableEntity
	}
	if errors.Is(err, equipment.ErrInventoryNumberExists) {
		return map[string]string{
			"inventory_number": "Оборудование с таким инвентарным номером уже существует",
		}, nethttp.StatusConflict
	}
	return map[string]string{}, nethttp.StatusInternalServerError
}

func errorsIsNotFound(err error) bool {
	return errors.Is(err, equipment.ErrNotFound)
}

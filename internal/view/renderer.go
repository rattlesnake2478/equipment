package view

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"time"

	"equipment/internal/equipment"
	webassets "equipment/web"
)

type Page struct {
	Title  string
	Active string
	Notice string
}

type StatusOption struct {
	Value    string
	Label    string
	Selected bool
}

type Renderer struct {
	templates map[string]*template.Template
}

var pageTemplates = map[string]string{
	"dashboard":        "pages/dashboard.html",
	"equipment_list":   "pages/equipment_list.html",
	"equipment_form":   "pages/equipment_form.html",
	"equipment_detail": "pages/equipment_detail.html",
	"error":            "pages/error.html",
}

func New() (*Renderer, error) {
	templateFS, err := fs.Sub(webassets.Files, "templates")
	if err != nil {
		return nil, fmt.Errorf("open embedded templates: %w", err)
	}

	renderer := &Renderer{templates: make(map[string]*template.Template, len(pageTemplates))}
	for name, pagePath := range pageTemplates {
		tmpl, err := template.New("layout").
			Funcs(template.FuncMap{
				"statusLabel": statusLabel,
				"statusClass": statusClass,
				"formatTime":  formatTime,
				"formatBytes": formatBytes,
			}).
			ParseFS(templateFS, "layout.html", "partials/weather.html", pagePath)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", name, err)
		}
		renderer.templates[name] = tmpl
	}
	return renderer, nil
}

func formatBytes(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f МБ", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f КБ", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d Б", size)
	}
}

func (r *Renderer) Render(
	w http.ResponseWriter,
	status int,
	name string,
	data any,
) error {
	tmpl, ok := r.templates[name]
	if !ok {
		return fmt.Errorf("template %q is not registered", name)
	}

	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, "layout", data); err != nil {
		return fmt.Errorf("execute template %s: %w", name, err)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := w.Write(body.Bytes())
	return err
}

func statusLabel(status equipment.Status) string {
	switch status {
	case equipment.StatusOperational:
		return "Исправно"
	case equipment.StatusFaulty:
		return "Неисправно"
	case equipment.StatusUnderRepair:
		return "На ремонте"
	default:
		return string(status)
	}
}

func statusClass(status equipment.Status) string {
	switch status {
	case equipment.StatusOperational:
		return "status-operational"
	case equipment.StatusFaulty:
		return "status-faulty"
	case equipment.StatusUnderRepair:
		return "status-repair"
	default:
		return ""
	}
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return value.In(moscowLocation()).Format("02.01.2006 15:04")
}

func moscowLocation() *time.Location {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*60*60)
	}
	return location
}

func StatusOptions(selected equipment.Status) []StatusOption {
	options := make([]StatusOption, 0, len(equipment.Statuses))
	for _, status := range equipment.Statuses {
		options = append(options, StatusOption{
			Value:    string(status),
			Label:    statusLabel(status),
			Selected: status == selected,
		})
	}
	return options
}

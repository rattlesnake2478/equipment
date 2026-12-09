package httpserver_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"equipment/internal/equipment"
	httpserver "equipment/internal/http"
	"equipment/internal/media"
	"equipment/internal/storage/sqlite"
	"equipment/internal/view"
)

func TestEquipmentPages(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "equipment.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	renderer, err := view.New()
	if err != nil {
		t.Fatalf("create renderer: %v", err)
	}
	service := equipment.NewService(sqlite.NewEquipmentRepository(db))
	uploadDir := filepath.Join(t.TempDir(), "uploads")
	photoService := media.NewService(sqlite.NewPhotoRepository(db), uploadDir)
	router := httpserver.NewRouter(service, photoService, renderer)

	assertPage(t, router, http.MethodGet, "/", http.StatusOK, "Состояние оборудования")
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, `id="rostov-weather"`)
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, `https://api.open-meteo.com/v1/forecast`)
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, `&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max`)
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, `&forecast_days=5`)
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, `id="weather-forecast"`)
	assertPage(t, router, http.MethodGet, "/equipment/new", http.StatusOK, "Добавить оборудование")
	assertPage(t, router, http.MethodGet, "/static/css/app.css", http.StatusOK, "--green")

	cspRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	cspResponse := httptest.NewRecorder()
	router.ServeHTTP(cspResponse, cspRequest)
	if csp := cspResponse.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self' https://api.open-meteo.com") {
		t.Fatalf("Content-Security-Policy does not allow Open-Meteo API requests: %q", csp)
	}

	form := url.Values{
		"name":             {"Кондиционер"},
		"model":            {"AC-900"},
		"inventory_number": {"CLIM-17"},
		"location_name":    {"Спа-центр"},
		"employee_name":    {"Мария Орлова"},
		"status":           {string(equipment.StatusUnderRepair)},
		"condition_note":   {"Ожидает замену компрессора"},
	}
	createRequest := httptest.NewRequest(
		http.MethodPost,
		"/equipment",
		strings.NewReader(form.Encode()),
	)
	createRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createResponse := httptest.NewRecorder()
	router.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusSeeOther {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}

	location := createResponse.Header().Get("Location")
	if !strings.HasPrefix(location, "/equipment/") {
		t.Fatalf("create redirect = %q", location)
	}
	assertPage(t, router, http.MethodGet, location, http.StatusOK, "Кондиционер")
	assertPage(t, router, http.MethodGet, location, http.StatusOK, "Ожидает замену компрессора")
	assertPage(t, router, http.MethodGet, location, http.StatusOK, "На ремонте")

	locationURL, err := url.Parse(location)
	if err != nil {
		t.Fatalf("parse equipment location: %v", err)
	}
	equipmentID, err := strconv.ParseInt(strings.TrimPrefix(locationURL.Path, "/equipment/"), 10, 64)
	if err != nil {
		t.Fatalf("parse equipment id: %v", err)
	}

	pngBytes, err := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
	)
	if err != nil {
		t.Fatalf("decode test PNG: %v", err)
	}
	uploadPhoto(t, router, equipmentID, "first.png", pngBytes)
	uploadPhoto(t, router, equipmentID, "second.png", pngBytes)

	photos, err := photoService.List(ctx, equipmentID)
	if err != nil {
		t.Fatalf("list photos: %v", err)
	}
	if len(photos) != 2 {
		t.Fatalf("photo count = %d, want 2", len(photos))
	}

	primary := photos[0]
	if !primary.IsPrimary {
		t.Fatalf("first photo is not primary: %+v", photos)
	}
	mediaRequest := httptest.NewRequest(http.MethodGet, "/media/"+strconv.FormatInt(primary.ID, 10), nil)
	mediaResponse := httptest.NewRecorder()
	router.ServeHTTP(mediaResponse, mediaRequest)
	if mediaResponse.Code != http.StatusOK {
		t.Fatalf("serve photo status = %d", mediaResponse.Code)
	}
	if contentType := mediaResponse.Header().Get("Content-Type"); contentType != "image/png" {
		t.Fatalf("photo content type = %q, want image/png", contentType)
	}
	if !bytes.Equal(mediaResponse.Body.Bytes(), pngBytes) {
		t.Fatal("served photo content differs from uploaded content")
	}

	secondary := photos[1]
	primaryRequest := httptest.NewRequest(
		http.MethodPost,
		"/equipment/"+strconv.FormatInt(equipmentID, 10)+"/photos/"+strconv.FormatInt(secondary.ID, 10)+"/primary",
		nil,
	)
	primaryResponse := httptest.NewRecorder()
	router.ServeHTTP(primaryResponse, primaryRequest)
	if primaryResponse.Code != http.StatusSeeOther {
		t.Fatalf("set primary photo status = %d, body = %s", primaryResponse.Code, primaryResponse.Body.String())
	}
	photos, err = photoService.List(ctx, equipmentID)
	if err != nil {
		t.Fatalf("list photos after primary change: %v", err)
	}
	if photos[0].ID != secondary.ID || !photos[0].IsPrimary {
		t.Fatalf("primary photo was not changed: %+v", photos)
	}

	deleteRequest := httptest.NewRequest(
		http.MethodPost,
		"/equipment/"+strconv.FormatInt(equipmentID, 10)+"/photos/"+strconv.FormatInt(secondary.ID, 10)+"/delete",
		nil,
	)
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusSeeOther {
		t.Fatalf("delete photo status = %d, body = %s", deleteResponse.Code, deleteResponse.Body.String())
	}

	photos, err = photoService.List(ctx, equipmentID)
	if err != nil {
		t.Fatalf("list photos after delete: %v", err)
	}
	if len(photos) != 1 || !photos[0].IsPrimary {
		t.Fatalf("photos after primary delete = %+v, want one primary photo", photos)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, secondary.StoredName)); !os.IsNotExist(err) {
		t.Fatalf("deleted photo file still exists: %v", err)
	}

	var invalidBody bytes.Buffer
	invalidWriter := multipart.NewWriter(&invalidBody)
	invalidPart, err := invalidWriter.CreateFormFile("photos", "notes.txt")
	if err != nil {
		t.Fatalf("create invalid multipart file: %v", err)
	}
	if _, err := invalidPart.Write([]byte("this is not an image")); err != nil {
		t.Fatalf("write invalid multipart file: %v", err)
	}
	if err := invalidWriter.Close(); err != nil {
		t.Fatalf("close invalid multipart writer: %v", err)
	}
	invalidRequest := httptest.NewRequest(
		http.MethodPost,
		"/equipment/"+strconv.FormatInt(equipmentID, 10)+"/photos",
		&invalidBody,
	)
	invalidRequest.Header.Set("Content-Type", invalidWriter.FormDataContentType())
	invalidResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidResponse, invalidRequest)
	if invalidResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid upload status = %d, want 422", invalidResponse.Code)
	}
	if !strings.Contains(invalidResponse.Body.String(), "Поддерживаются только фотографии") {
		t.Fatalf("invalid upload response does not contain validation message: %s", invalidResponse.Body.String())
	}

	assertPage(
		t,
		router,
		http.MethodGet,
		"/equipment?q=%D0%9A%D0%9E%D0%9D%D0%94%D0%98%D0%A6%D0%98%D0%9E%D0%9D%D0%95%D0%A0",
		http.StatusOK,
		"Кондиционер",
	)
	assertPage(t, router, http.MethodGet, "/", http.StatusOK, ">1<")
}

func uploadPhoto(
	t *testing.T,
	handler http.Handler,
	equipmentID int64,
	name string,
	content []byte,
) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("photos", name)
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(
		http.MethodPost,
		"/equipment/"+strconv.FormatInt(equipmentID, 10)+"/photos",
		&body,
	)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("upload photo %s status = %d, body = %s", name, response.Code, response.Body.String())
	}
}

func assertPage(
	t *testing.T,
	handler http.Handler,
	method string,
	path string,
	wantStatus int,
	wantBody string,
) {
	t.Helper()

	request := httptest.NewRequest(method, path, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	body, err := io.ReadAll(response.Result().Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if response.Code != wantStatus {
		t.Fatalf("%s %s status = %d, want %d; body = %s", method, path, response.Code, wantStatus, body)
	}
	if !strings.Contains(string(body), wantBody) {
		t.Fatalf("%s %s body does not contain %q", method, path, wantBody)
	}
}

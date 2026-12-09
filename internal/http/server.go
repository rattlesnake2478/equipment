package httpserver

import (
	"errors"
	"io/fs"
	"log"
	"mime"
	nethttp "net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"equipment/internal/equipment"
	"equipment/internal/media"
	"equipment/internal/view"
	webassets "equipment/web"
)

type Server struct {
	equipment *equipment.Service
	media     *media.Service
	renderer  *view.Renderer
}

func NewRouter(
	equipmentService *equipment.Service,
	mediaService *media.Service,
	renderer *view.Renderer,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	server := &Server{
		equipment: equipmentService,
		media:     mediaService,
		renderer:  renderer,
	}
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://world-weather.ru https://meteogu.ru https://app5.weatherwidget.org https://weatherwidget.org; style-src 'self' 'unsafe-inline' https://weatherwidget.org https://*.weatherwidget.org; img-src 'self' data: https:; connect-src 'self' https://api.open-meteo.com https://weatherwidget.org https://*.weatherwidget.org; frame-src https://weatherwidget.org https://*.weatherwidget.org; font-src 'self' data:; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		c.Header("Referrer-Policy", "same-origin")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Next()
	})
	_ = router.SetTrustedProxies(nil)

	staticFS, err := fs.Sub(webassets.Files, "static")
	if err != nil {
		panic("open embedded static files: " + err.Error())
	}
	router.StaticFS("/static", nethttp.FS(staticFS))

	router.GET("/healthz", func(c *gin.Context) {
		c.String(nethttp.StatusOK, "ok")
	})
	router.GET("/", server.dashboard)
	router.GET("/equipment", server.listEquipment)
	router.GET("/equipment/new", server.newEquipment)
	router.POST("/equipment", server.createEquipment)
	router.GET("/equipment/:id", server.showEquipment)
	router.GET("/equipment/:id/edit", server.editEquipment)
	router.POST("/equipment/:id", server.updateEquipment)
	router.POST("/equipment/:id/photos", server.uploadPhotos)
	router.POST("/equipment/:id/photos/:photoID/delete", server.deletePhoto)
	router.POST("/equipment/:id/photos/:photoID/primary", server.setPrimaryPhoto)
	router.GET("/media/:photoID", server.showPhoto)

	return router
}

func (s *Server) dashboard(c *gin.Context) {
	counters, err := s.equipment.Counters(c.Request.Context())
	if err != nil {
		s.internalError(c, "Не удалось загрузить сводку", err)
		return
	}

	recent, err := s.equipment.List(c.Request.Context(), equipment.Filter{Limit: 5})
	if err != nil {
		s.internalError(c, "Не удалось загрузить оборудование", err)
		return
	}

	s.render(c, nethttp.StatusOK, "dashboard", dashboardPage{
		Page:     view.Page{Title: "Обзор", Active: "dashboard"},
		Counters: counters,
		Recent:   recent,
	})
}

func (s *Server) listEquipment(c *gin.Context) {
	query := c.Query("q")
	selectedStatus := c.Query("status")
	status := equipment.Status("")
	if parsed, ok := equipment.ParseStatus(selectedStatus); ok {
		status = parsed
	} else {
		selectedStatus = ""
	}

	items, err := s.equipment.List(c.Request.Context(), equipment.Filter{
		Query:  query,
		Status: status,
		Limit:  200,
	})
	if err != nil {
		s.internalError(c, "Не удалось загрузить список оборудования", err)
		return
	}

	s.render(c, nethttp.StatusOK, "equipment_list", equipmentListPage{
		Page:           view.Page{Title: "Оборудование", Active: "equipment"},
		Items:          items,
		Count:          len(items),
		Query:          query,
		SelectedStatus: selectedStatus,
		StatusOptions:  view.StatusOptions(status),
	})
}

func (s *Server) newEquipment(c *gin.Context) {
	suggestions, err := s.equipment.Suggestions(c.Request.Context())
	if err != nil {
		s.internalError(c, "Не удалось подготовить форму", err)
		return
	}

	s.render(c, nethttp.StatusOK, "equipment_form", equipmentFormPage{
		Page:          view.Page{Title: "Новое оборудование", Active: "equipment"},
		Action:        "/equipment",
		Form:          equipmentForm{Status: string(equipment.StatusOperational)},
		Errors:        map[string]string{},
		Suggestions:   suggestions,
		StatusOptions: view.StatusOptions(equipment.StatusOperational),
	})
}

func (s *Server) createEquipment(c *gin.Context) {
	input := equipment.Input{
		Name:            c.PostForm("name"),
		Model:           c.PostForm("model"),
		InventoryNumber: c.PostForm("inventory_number"),
		LocationName:    c.PostForm("location_name"),
		EmployeeName:    c.PostForm("employee_name"),
		Status:          equipment.Status(c.PostForm("status")),
		ConditionNote:   c.PostForm("condition_note"),
	}

	id, err := s.equipment.Create(c.Request.Context(), input)
	if err != nil {
		s.renderCreateError(c, input, err)
		return
	}

	c.Redirect(nethttp.StatusSeeOther, "/equipment/"+strconv.FormatInt(id, 10)+"?created=1")
}

func (s *Server) showEquipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	item, err := s.equipment.Get(c.Request.Context(), id)
	if err != nil {
		s.handleEquipmentError(c, err, "Оборудование не найдено", "Карточка с таким идентификатором отсутствует.")
		return
	}
	history, err := s.equipment.ConditionHistory(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "Не удалось загрузить историю состояния", err)
		return
	}
	photos, err := s.media.List(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "Не удалось загрузить фотографии", err)
		return
	}

	notice := ""
	if c.Query("created") == "1" {
		notice = "Оборудование добавлено в реестр."
	} else if c.Query("updated") == "1" {
		notice = "Изменения сохранены."
	} else if c.Query("photos_added") == "1" {
		notice = "Фотографии загружены."
	} else if c.Query("photo_deleted") == "1" {
		notice = "Фотография удалена."
	} else if c.Query("primary_photo") == "1" {
		notice = "Главная фотография изменена."
	}

	s.render(c, nethttp.StatusOK, "equipment_detail", equipmentDetailPage{
		Page:      view.Page{Title: item.Name, Active: "equipment", Notice: notice},
		Equipment: item,
		History:   history,
		Photos:    photos,
	})
}

func (s *Server) uploadPhotos(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if _, err := s.equipment.Get(c.Request.Context(), id); err != nil {
		s.handleEquipmentError(c, err, "Оборудование не найдено", "Карточка с таким идентификатором отсутствует.")
		return
	}

	c.Request.Body = nethttp.MaxBytesReader(c.Writer, c.Request.Body, media.MaxUploadRequestSize)
	form, err := c.MultipartForm()
	if err != nil {
		message := "Не удалось прочитать загруженные файлы"
		var maxBytesError *nethttp.MaxBytesError
		if errors.As(err, &maxBytesError) {
			message = "Размер загружаемых файлов превышает допустимый"
		}
		s.renderEquipmentDetail(c, id, nethttp.StatusUnprocessableEntity, "", message)
		return
	}
	defer form.RemoveAll()

	if _, err := s.media.UploadMany(c.Request.Context(), id, form.File["photos"]); err != nil {
		var validationError *media.ValidationError
		if errors.As(err, &validationError) {
			s.renderEquipmentDetail(c, id, nethttp.StatusUnprocessableEntity, "", validationError.Message)
			return
		}
		s.internalError(c, "Не удалось сохранить фотографии", err)
		return
	}

	c.Redirect(nethttp.StatusSeeOther, "/equipment/"+strconv.FormatInt(id, 10)+"?photos_added=1")
}

func (s *Server) deletePhoto(c *gin.Context) {
	equipmentID, ok := parseID(c)
	if !ok {
		return
	}
	photoID, ok := parsePositiveID(c, "photoID")
	if !ok {
		return
	}

	if err := s.media.Delete(c.Request.Context(), equipmentID, photoID); err != nil {
		if errors.Is(err, media.ErrPhotoNotFound) {
			s.photoNotFound(c, "Возможно, фотография уже была удалена.")
			return
		}
		s.internalError(c, "Не удалось удалить фотографию", err)
		return
	}

	c.Redirect(nethttp.StatusSeeOther, "/equipment/"+strconv.FormatInt(equipmentID, 10)+"?photo_deleted=1")
}

func (s *Server) setPrimaryPhoto(c *gin.Context) {
	equipmentID, ok := parseID(c)
	if !ok {
		return
	}
	photoID, ok := parsePositiveID(c, "photoID")
	if !ok {
		return
	}

	if err := s.media.SetPrimary(c.Request.Context(), equipmentID, photoID); err != nil {
		if errors.Is(err, media.ErrPhotoNotFound) {
			s.photoNotFound(c, "Не удалось выбрать эту фотографию в качестве главной.")
			return
		}
		s.internalError(c, "Не удалось выбрать главную фотографию", err)
		return
	}

	c.Redirect(nethttp.StatusSeeOther, "/equipment/"+strconv.FormatInt(equipmentID, 10)+"?primary_photo=1")
}

func (s *Server) showPhoto(c *gin.Context) {
	photoID, ok := parsePositiveID(c, "photoID")
	if !ok {
		return
	}

	file, photo, err := s.media.Open(c.Request.Context(), photoID)
	if err != nil {
		if errors.Is(err, media.ErrPhotoNotFound) {
			c.Status(nethttp.StatusNotFound)
			return
		}
		s.internalError(c, "Не удалось открыть фотографию", err)
		return
	}
	defer file.Close()

	c.Header("Content-Type", photo.MIMEType)
	c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{
		"filename": photo.OriginalName,
	}))
	c.Header("Cache-Control", "private, max-age=3600")
	nethttp.ServeContent(c.Writer, c.Request, photo.OriginalName, photo.CreatedAt, file)
}

func (s *Server) renderEquipmentDetail(
	c *gin.Context,
	id int64,
	status int,
	notice string,
	photoError string,
) {
	item, err := s.equipment.Get(c.Request.Context(), id)
	if err != nil {
		s.handleEquipmentError(c, err, "Оборудование не найдено", "Карточка с таким идентификатором отсутствует.")
		return
	}
	history, err := s.equipment.ConditionHistory(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "Не удалось загрузить историю состояния", err)
		return
	}
	photos, err := s.media.List(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "Не удалось загрузить фотографии", err)
		return
	}

	s.render(c, status, "equipment_detail", equipmentDetailPage{
		Page:       view.Page{Title: item.Name, Active: "equipment", Notice: notice},
		Equipment:  item,
		History:    history,
		Photos:     photos,
		PhotoError: photoError,
	})
}

func (s *Server) photoNotFound(c *gin.Context, message string) {
	s.render(c, nethttp.StatusNotFound, "error", errorPage{
		Page:    view.Page{Title: "Фотография не найдена", Active: "equipment"},
		Code:    nethttp.StatusNotFound,
		Heading: "Фотография не найдена",
		Message: message,
	})
}

func (s *Server) editEquipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	item, err := s.equipment.Get(c.Request.Context(), id)
	if err != nil {
		s.handleEquipmentError(c, err, "Оборудование не найдено", "Карточка с таким идентификатором отсутствует.")
		return
	}
	suggestions, err := s.equipment.Suggestions(c.Request.Context())
	if err != nil {
		s.internalError(c, "Не удалось подготовить форму", err)
		return
	}

	s.render(c, nethttp.StatusOK, "equipment_form", equipmentFormPage{
		Page:          view.Page{Title: "Изменить " + item.Name, Active: "equipment"},
		Action:        "/equipment/" + strconv.FormatInt(id, 10),
		Editing:       true,
		Form:          formFromEquipment(item),
		Errors:        map[string]string{},
		Suggestions:   suggestions,
		StatusOptions: view.StatusOptions(item.Status),
	})
}

func (s *Server) updateEquipment(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	input := equipment.Input{
		Name:            c.PostForm("name"),
		Model:           c.PostForm("model"),
		InventoryNumber: c.PostForm("inventory_number"),
		LocationName:    c.PostForm("location_name"),
		EmployeeName:    c.PostForm("employee_name"),
		Status:          equipment.Status(c.PostForm("status")),
		ConditionNote:   c.PostForm("condition_note"),
	}

	if err := s.equipment.Update(c.Request.Context(), id, input); err != nil {
		s.renderUpdateError(c, id, input, err)
		return
	}

	c.Redirect(nethttp.StatusSeeOther, "/equipment/"+strconv.FormatInt(id, 10)+"?updated=1")
}

func (s *Server) renderCreateError(c *gin.Context, input equipment.Input, err error) {
	fields, status := formErrorFields(err)
	if status == nethttp.StatusInternalServerError {
		s.internalError(c, "Не удалось сохранить оборудование", err)
		return
	}

	suggestions, suggestionErr := s.equipment.Suggestions(c.Request.Context())
	if suggestionErr != nil {
		s.internalError(c, "Не удалось подготовить форму", suggestionErr)
		return
	}

	s.render(c, status, "equipment_form", equipmentFormPage{
		Page:          view.Page{Title: "Новое оборудование", Active: "equipment"},
		Action:        "/equipment",
		Form:          formFromInput(input),
		Errors:        fields,
		Suggestions:   suggestions,
		StatusOptions: view.StatusOptions(input.Status),
	})
}

func (s *Server) renderUpdateError(c *gin.Context, id int64, input equipment.Input, err error) {
	fields, status := formErrorFields(err)
	if errorsIsNotFound(err) {
		s.handleEquipmentError(c, err, "Оборудование не найдено", "Карточка с таким идентификатором отсутствует.")
		return
	}
	if status == nethttp.StatusInternalServerError {
		s.internalError(c, "Не удалось сохранить изменения", err)
		return
	}

	suggestions, suggestionErr := s.equipment.Suggestions(c.Request.Context())
	if suggestionErr != nil {
		s.internalError(c, "Не удалось подготовить форму", suggestionErr)
		return
	}

	s.render(c, status, "equipment_form", equipmentFormPage{
		Page:          view.Page{Title: "Изменить оборудование", Active: "equipment"},
		Action:        "/equipment/" + strconv.FormatInt(id, 10),
		Editing:       true,
		Form:          formFromInput(input),
		Errors:        fields,
		Suggestions:   suggestions,
		StatusOptions: view.StatusOptions(input.Status),
	})
}

func (s *Server) internalError(c *gin.Context, heading string, err error) {
	c.Error(err)
	log.Printf("request error: %v", err)
	s.render(c, nethttp.StatusInternalServerError, "error", errorPage{
		Page:    view.Page{Title: "Ошибка", Active: ""},
		Code:    nethttp.StatusInternalServerError,
		Heading: heading,
		Message: "Повторите действие позже. Если ошибка сохраняется, проверьте журнал приложения.",
	})
}

func (s *Server) handleEquipmentError(c *gin.Context, err error, heading, message string) {
	if errorsIsNotFound(err) {
		s.render(c, nethttp.StatusNotFound, "error", errorPage{
			Page:    view.Page{Title: "Не найдено", Active: "equipment"},
			Code:    nethttp.StatusNotFound,
			Heading: heading,
			Message: message,
		})
		return
	}
	s.internalError(c, heading, err)
}

func (s *Server) render(c *gin.Context, status int, name string, data any) {
	if err := s.renderer.Render(c.Writer, status, name, data); err != nil {
		c.Error(err)
		log.Printf("render %s: %v", name, err)
	}
}

func parseID(c *gin.Context) (int64, bool) {
	return parsePositiveID(c, "id")
}

func parsePositiveID(c *gin.Context, parameter string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(parameter), 10, 64)
	if err != nil || id <= 0 {
		if err != nil {
			_ = c.Error(err)
		}
		c.String(nethttp.StatusBadRequest, "Некорректный идентификатор")
		return 0, false
	}
	return id, true
}

package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"equipment/internal/config"
	"equipment/internal/equipment"
	apphttp "equipment/internal/http"
	"equipment/internal/media"
	"equipment/internal/storage/sqlite"
	"equipment/internal/view"
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		return fmt.Errorf("create upload directory: %w", err)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	db, err := sqlite.Open(startupCtx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()

	renderer, err := view.New()
	if err != nil {
		return err
	}
	repository := sqlite.NewEquipmentRepository(db)
	equipmentService := equipment.NewService(repository)
	photoRepository := sqlite.NewPhotoRepository(db)
	photoService := media.NewService(photoRepository, cfg.UploadDir)
	router := apphttp.NewRouter(equipmentService, photoService, renderer)

	server := &nethttp.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("equipment server listening on http://%s", cfg.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	signalCtx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	select {
	case <-signalCtx.Done():
		log.Printf("shutdown signal received")
	case err := <-serverErrors:
		if !errors.Is(err, nethttp.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}

	return nil
}

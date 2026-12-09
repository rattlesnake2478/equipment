package config

import (
	"fmt"
	"os"
)

type Config struct {
	Addr         string
	DatabasePath string
	UploadDir    string
}

func Load() (Config, error) {
	cfg := Config{
		Addr:         envOrDefault("APP_ADDR", "127.0.0.1:8080"),
		DatabasePath: envOrDefault("DATABASE_PATH", "data/equipment.db"),
		UploadDir:    envOrDefault("UPLOAD_DIR", "data/uploads"),
	}

	if cfg.Addr == "" {
		return Config{}, fmt.Errorf("APP_ADDR cannot be empty")
	}
	if cfg.DatabasePath == "" {
		return Config{}, fmt.Errorf("DATABASE_PATH cannot be empty")
	}
	if cfg.UploadDir == "" {
		return Config{}, fmt.Errorf("UPLOAD_DIR cannot be empty")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

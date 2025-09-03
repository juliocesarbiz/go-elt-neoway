package config

import (
	"log"
	"os"
	"strconv"
)


type Config struct {
	DatabaseDialect string
	DatabaseURL     string
	BatchSize       int
	MaxInFlight     int
	SchemaFile      string
	Delimiter       string
	OneShot         bool
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Load() Config {
	batch := 1000
	if v := os.Getenv("BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			batch = n
		}
	}
	inflight := 4
	if v := os.Getenv("MAX_IN_FLIGHT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			inflight = n
		}
	}
	oneShot := false
	if v := os.Getenv("ONE_SHOT"); v == "1" || v == "true" {
		oneShot = true
	}
	cfg := Config{
		DatabaseDialect: getenv("DATABASE_DIALECT", "postgres"),
		DatabaseURL:     getenv("DATABASE_URL", "postgres://postgres:postgres@postgres:5432/postgres?sslmode=disable"),
		BatchSize:       batch,
		MaxInFlight:     inflight,
		SchemaFile:      getenv("SCHEMA_FILE", "./schema/sample_ptbr.yaml"),
		Delimiter:       os.Getenv("DELIMITER"),
		OneShot:         oneShot,
	}
	log.Printf("[INFO] config %s", map[string]any{
		"dialect": cfg.DatabaseDialect, "batch": cfg.BatchSize, "inflight": cfg.MaxInFlight,
		"schema": cfg.SchemaFile, "delim": cfg.Delimiter, "oneshot": cfg.OneShot,
	})
	return cfg
}

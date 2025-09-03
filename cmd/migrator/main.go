package main

import (
	"context"
	"log"

	"github.com/example/go-etl-agnostic/internal/config"
	"github.com/example/go-etl-agnostic/internal/logx"
	"github.com/example/go-etl-agnostic/internal/storage"
)

func main() {
	logx.Setup("migrator")
	cfg := config.Load()
	ctx := context.Background()

	store, err := storage.NewStore(ctx, cfg.DatabaseDialect, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}

	if err := store.EnsureSchema(ctx); err != nil {
		logx.Errorf("migrator: falhou EnsureSchema: %v", err)
		panic(err)
	}
	logx.Infof("migrator: ok")
}

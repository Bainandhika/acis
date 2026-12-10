package main

import (
	"log"

	"github.com/Bainandhika/acis/backend/internal/config"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/bootstrap"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/shared/logger"
)

func main() {
	cfg, err := config.Load("acis-config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	logger.Init(cfg.Log.Dir, cfg.Log.Level)
	defer logger.Close()

	db, err := database.NewDualPool(cfg.AppDSN(), cfg.AdminDSN())
	if err != nil {
		log.Fatalf("Failed to initialize dual database connection pools: %v", err)
	}
	defer db.Close()

	srv := bootstrap.NewServer(cfg, db)
	if err := srv.Start(); err != nil {
		log.Fatalf("Failed to start application server: %v", err)
	}
}

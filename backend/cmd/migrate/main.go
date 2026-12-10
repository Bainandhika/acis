package main

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bainandhika/acis/backend/internal/config"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func main() {
	cfg, err := config.Load("acis-config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	dsn := cfg.AdminDSN()
	db, err := database.NewConnection(dsn)
	if err != nil {
		log.Fatalf("Failed to initialize database connection pool: %v", err)
	}
	defer db.Close()
	log.Println("Connected to database")

	createMigrationsTable(db.DB)

	migrationsDir := resolveMigrationsDir()
	log.Printf("Using migrations directory: %s\n", migrationsDir)

	runMigrations(db.DB, migrationsDir)
}

func resolveMigrationsDir() string {
	if dir := os.Getenv("MIGRATIONS_DIR"); dir != "" {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}

	candidates := []string{
		"../migrations",
		"../../migrations",
		"./migrations",
		"/app/migrations",
	}

	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}

	return "../migrations"
}

func createMigrationsTable(db *sqlx.DB) {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		)
	`
	if _, err := db.Exec(query); err != nil {
		log.Fatalf("Failed to create migrations table: %v", err)
	}
	log.Println("Migrations tracking table ready")
}

func runMigrations(db *sqlx.DB, migrationsDir string) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Fatalf("Failed to read migrations directory %s: %v", migrationsDir, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	applied := getAppliedMigrations(db)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		if applied[entry.Name()] {
			log.Printf("Skipping %s (already applied)", entry.Name())
			continue
		}

		log.Printf("Applying migration: %s", entry.Name())

		filePath := filepath.Join(migrationsDir, entry.Name())
		contentBytes, err := os.ReadFile(filePath)
		if err != nil {
			log.Fatalf("Failed to read migration file %s: %v", entry.Name(), err)
		}

		sqlContent := string(contentBytes)
		if strings.Contains(sqlContent, "-- +goose Down") {
			parts := strings.Split(sqlContent, "-- +goose Down")
			sqlContent = parts[0]
		}

		tx, err := db.Begin()
		if err != nil {
			log.Fatalf("Failed to begin transaction: %v", err)
		}

		if _, err := tx.Exec(sqlContent); err != nil {
			_ = tx.Rollback()
			log.Fatalf("Failed to execute migration %s: %v", entry.Name(), err)
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES ($1)", entry.Name()); err != nil {
			_ = tx.Rollback()
			log.Fatalf("Failed to record migration %s: %v", entry.Name(), err)
		}

		if err := tx.Commit(); err != nil {
			log.Fatalf("Failed to commit migration %s: %v", entry.Name(), err)
		}

		log.Printf("Applied %s", entry.Name())
	}

	log.Println("All migrations completed successfully")
}

func getAppliedMigrations(db *sqlx.DB) map[string]bool {
	applied := make(map[string]bool)

	var versions []string
	if err := db.Select(&versions, "SELECT version FROM schema_migrations"); err != nil {
		log.Fatalf("Failed to get applied migrations: %v", err)
	}

	for _, v := range versions {
		applied[v] = true
	}

	return applied
}

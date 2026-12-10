package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandEnv(t *testing.T) {
	t.Setenv("TEST_VAR_1", "custom_value")

	input := `host: "${TEST_VAR_1}"
port: "${TEST_VAR_UNSET:5432}"`

	result := expandEnv(input)
	expected := `host: "custom_value"
port: "5432"`

	if result != expected {
		t.Fatalf("expected:\n%s\ngot:\n%s", expected, result)
	}
}

func TestLoadConfig(t *testing.T) {
	tmpDir := t.TempDir()
	yamlFile := filepath.Join(tmpDir, "acis-config.yaml")

	content := `server:
  port: "${TEST_PORT:8081}"
  grpc_port: "9095"
database:
  app_dsn: "postgresql://app_user:app_pass@127.0.0.1:6543/postgres?sslmode=require"
  admin_dsn: "postgresql://admin_user:admin_pass@127.0.0.1:5432/postgres?sslmode=require"
supabase:
  jwks_url: "https://example.supabase.co/auth/v1/.well-known/jwks.json"
kafka:
  brokers: "kafka-1:9092, kafka-2:9092"
worker:
  grpc_addr: "acis_worker:9090"
internal:
  secret: "test_internal_secret"`

	if err := os.WriteFile(yamlFile, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config file: %v", err)
	}

	cfg, err := Load(yamlFile)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}
	if cfg.Server.Port != "8081" {
		t.Errorf("expected Server.Port 8081, got %s", cfg.Server.Port)
	}
	if cfg.Server.GRPCPort != "9095" {
		t.Errorf("expected Server.GRPCPort 9095, got %s", cfg.Server.GRPCPort)
	}
	if cfg.Database.AppDSN != "postgresql://app_user:app_pass@127.0.0.1:6543/postgres?sslmode=require" {
		t.Errorf("expected Database.AppDSN matching config, got %s", cfg.Database.AppDSN)
	}
	if cfg.Database.AdminDSN != "postgresql://admin_user:admin_pass@127.0.0.1:5432/postgres?sslmode=require" {
		t.Errorf("expected Database.AdminDSN matching config, got %s", cfg.Database.AdminDSN)
	}
	if cfg.Supabase.JWKSURL != "https://example.supabase.co/auth/v1/.well-known/jwks.json" {
		t.Errorf("expected Supabase.JWKSURL matching config, got %s", cfg.Supabase.JWKSURL)
	}
	if brokers := cfg.Kafka.Brokers(); len(brokers) != 2 || brokers[0] != "kafka-1:9092" || brokers[1] != "kafka-2:9092" {
		t.Errorf("unexpected kafka brokers: %v", brokers)
	}
	if cfg.Worker.GRPCAddr != "acis_worker:9090" {
		t.Errorf("expected Worker.GRPCAddr 'acis_worker:9090', got %s", cfg.Worker.GRPCAddr)
	}
	if cfg.Internal.Secret != "test_internal_secret" {
		t.Errorf("expected Internal.Secret 'test_internal_secret', got %s", cfg.Internal.Secret)
	}
}

func TestLoadConfig_FallbackBuiltInDefaults(t *testing.T) {
	t.Setenv("KAFKA_BROKERS", "broker.local:9092")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,https://acis.example.com")

	// Empty path inside clean temp dir falls back to built-in template
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("expected fallback config load to succeed, got %v", err)
	}
	if brokers := cfg.Kafka.Brokers(); len(brokers) != 1 || brokers[0] != "broker.local:9092" {
		t.Fatalf("expected env kafka broker, got %v", brokers)
	}
	if len(cfg.CORS.AllowedOrigins) != 2 {
		t.Fatalf("expected 2 CORS origins from env, got %v", cfg.CORS.AllowedOrigins)
	}
}

package config

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Port                    string `yaml:"port"`
	Mode                    string `yaml:"mode"`
	GRPCPort                string `yaml:"grpc_port"`
	WorkerObservabilityPort string `yaml:"worker_observability_port"`
}

type DatabaseConfig struct {
	AppDSN   string `yaml:"app_dsn"`
	AdminDSN string `yaml:"admin_dsn"`
}

type SupabaseConfig struct {
	JWKSURL string `yaml:"jwks_url"`
}

type LogConfig struct {
	Dir   string `yaml:"dir"`
	Level string `yaml:"level"`
}

type RedisConfig struct {
	URL      string `yaml:"url"`
	Host     string `yaml:"host"`
	Port     string `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type KafkaConfig struct {
	BrokersRaw string `yaml:"brokers"`
}

// Brokers returns the parsed list of Kafka bootstrap broker addresses.
func (k KafkaConfig) Brokers() []string {
	var out []string
	for _, b := range strings.Split(k.BrokersRaw, ",") {
		if trimmed := strings.TrimSpace(b); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return []string{"localhost:29092"}
	}
	return out
}

type WorkerConfig struct {
	GRPCAddr string `yaml:"grpc_addr"`
}

type InternalConfig struct {
	Secret string `yaml:"secret"`
}

type CORSConfig struct {
	AllowedOrigins []string `yaml:"allowed_origins"`
}

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Supabase SupabaseConfig `yaml:"supabase"`
	Log      LogConfig      `yaml:"log"`
	Redis    RedisConfig    `yaml:"redis"`
	Kafka    KafkaConfig    `yaml:"kafka"`
	Worker   WorkerConfig   `yaml:"worker"`
	Internal InternalConfig `yaml:"internal"`
	CORS     CORSConfig     `yaml:"cors"`
}

const defaultYAMLTemplate = `server:
  port: "${PORT:8080}"
  mode: "${SERVER_MODE:debug}"
  grpc_port: "${GRPC_PORT:9090}"
  worker_observability_port: "${WORKER_OBS_PORT:9091}"
database:
  app_dsn: "${DATABASE_APP_DSN:}"
  admin_dsn: "${DATABASE_ADMIN_DSN:}"
supabase:
  jwks_url: "${SUPABASE_JWKS_URL:}"
log:
  dir: "${LOG_DIR:./logs}"
  level: "${LOG_LEVEL:info}"
redis:
  url: "${REDIS_URL:}"
  host: "${REDIS_HOST:localhost}"
  port: "${REDIS_PORT:6379}"
  password: "${REDIS_PASSWORD:}"
  db: ${REDIS_DB:0}
kafka:
  brokers: "${KAFKA_BROKERS:localhost:29092}"
worker:
  grpc_addr: "${WORKER_GRPC_ADDR:localhost:9090}"
internal:
  secret: "${INTERNAL_SECRET:acis-internal-dev-secret}"
cors:
  allowed_origins:
    - "http://localhost:5173"
`

var envPattern = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)(?::([^}]*))?\}`)

// expandEnv replaces ${VAR:default} or ${VAR} in string with environment variable or default value.
func expandEnv(s string) string {
	return envPattern.ReplaceAllStringFunc(s, func(match string) string {
		submatches := envPattern.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}
		varName := submatches[1]
		defaultVal := ""
		if len(submatches) >= 3 {
			defaultVal = submatches[2]
		}
		if val, ok := os.LookupEnv(varName); ok && val != "" {
			return val
		}
		return defaultVal
	})
}

// Load reads .env and configPath (falling back to acis-config.yaml.example or built-in defaults).
func Load(configPath string) (*Config, error) {
	if err := godotenv.Load(".env"); err != nil {
		log.Println("Notice: .env file not found or skipped, using system environment variables")
	}

	if configPath == "" {
		configPath = "acis-config.yaml"
	}

	var rawYAML string
	content, err := os.ReadFile(configPath)
	if err == nil {
		rawYAML = string(content)
	} else if configPath == "acis-config.yaml" {
		if exampleContent, exErr := os.ReadFile("acis-config.yaml.example"); exErr == nil {
			log.Println("Notice: acis-config.yaml not found, using acis-config.yaml.example")
			rawYAML = string(exampleContent)
		} else {
			log.Println("Notice: config YAML not found, using 12-factor environment defaults")
			rawYAML = defaultYAMLTemplate
		}
	} else {
		return nil, fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	expandedContent := expandEnv(rawYAML)

	var cfg Config
	if err := yaml.Unmarshal([]byte(expandedContent), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse YAML config: %w", err)
	}

	applyDefaults(&cfg)
	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port == "" {
		cfg.Server.Port = "8080"
	}
	if cfg.Server.GRPCPort == "" {
		cfg.Server.GRPCPort = "9090"
	}
	if cfg.Server.WorkerObservabilityPort == "" {
		cfg.Server.WorkerObservabilityPort = "9091"
	}
	if cfg.Server.Mode == "" {
		cfg.Server.Mode = "debug"
	}
	if cfg.Worker.GRPCAddr == "" {
		cfg.Worker.GRPCAddr = "localhost:9090"
	}
	if cfg.Internal.Secret == "" {
		cfg.Internal.Secret = "acis-internal-dev-secret"
	}
	if envOrigins := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); envOrigins != "" {
		var parsed []string
		for _, o := range strings.Split(envOrigins, ",") {
			if trimmed := strings.TrimSpace(o); trimmed != "" {
				parsed = append(parsed, trimmed)
			}
		}
		if len(parsed) > 0 {
			cfg.CORS.AllowedOrigins = parsed
		}
	}
	if len(cfg.CORS.AllowedOrigins) == 0 {
		cfg.CORS.AllowedOrigins = []string{"http://localhost:5173"}
	}
}

// AppDSN returns the DSN for user-scoped operations with RLS.
func (c *Config) AppDSN() string {
	return c.Database.AppDSN
}

// AdminDSN returns the DSN for admin / internal operations (bypassing RLS).
func (c *Config) AdminDSN() string {
	return c.Database.AdminDSN
}

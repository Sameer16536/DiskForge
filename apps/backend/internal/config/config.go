package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/joho/godotenv"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	Primary       Primary              `koanf:"primary" validate:"required"`
	Server        ServerConfig         `koanf:"server" validate:"required"`
	Database      DatabaseConfig       `koanf:"database" validate:"required"`
	Auth          AuthConfig           `koanf:"auth" validate:"required"`
	Redis         RedisConfig          `koanf:"redis" validate:"required"`
	Integration   IntegrationConfig    `koanf:"integration" validate:"required"`
	Observability *ObservabilityConfig `koanf:"observability" validate:"required"`
}

// Primary holds top-level runtime mode settings.
// Standalone=true allows running local storage/RAR/virus-scan workflows without Postgres or Redis.
type Primary struct {
	Env        string `koanf:"env" validate:"required,oneof=local development staging production"`
	Standalone bool   `koanf:"standalone"`
}

type ServerConfig struct {
	Host               string   `koanf:"host" validate:"required"`
	Port               string   `koanf:"port" validate:"required"`
	ReadTimeout        int      `koanf:"read_timeout" validate:"gt=0"`
	WriteTimeout       int      `koanf:"write_timeout" validate:"gt=0"`
	IdleTimeout        int      `koanf:"idle_timeout" validate:"gt=0"`
	CORSAllowedOrigins []string `koanf:"cors_allowed_origins" validate:"required,min=1"`
}

type DatabaseConfig struct {
	Host            string `koanf:"host" validate:"required"`
	Port            int    `koanf:"port" validate:"gt=0,lte=65535"`
	User            string `koanf:"user" validate:"required"`
	Password        string `koanf:"password"`
	Name            string `koanf:"name" validate:"required"`
	SSLMode         string `koanf:"ssl_mode" validate:"required,oneof=disable allow prefer require verify-ca verify-full"`
	MaxOpenConns    int    `koanf:"max_open_conns" validate:"gt=0"`
	MaxIdleConns    int    `koanf:"max_idle_conns" validate:"gte=0"`
	ConnMaxLifetime int    `koanf:"conn_max_lifetime" validate:"gt=0"`
	ConnMaxIdleTime int    `koanf:"conn_max_idle_time" validate:"gt=0"`
}

type RedisConfig struct {
	Address string `koanf:"address" validate:"required"`
}

type IntegrationConfig struct {
	ResendAPIKey string `koanf:"resend_api_key" validate:"required"`
}

type AuthConfig struct {
	SecretKey string `koanf:"secret_key" validate:"required"`
}

// defaultConfig returns a Config pre-populated with local-friendly defaults so
// CLI tools and standalone desktop HTTP mode start cleanly on 127.0.0.1 without a .env file.
func defaultConfig() *Config {
	return &Config{
		Primary: Primary{
			Env:        "local",
			Standalone: true,
		},
		Server: ServerConfig{
			Host:               "127.0.0.1",
			Port:               "8080",
			ReadTimeout:        600,
			WriteTimeout:       600,
			IdleTimeout:        120,
			CORSAllowedOrigins: []string{"http://localhost:3000", "http://127.0.0.1:3000"},
		},
		Database: DatabaseConfig{
			Host:            "localhost",
			Port:            5432,
			User:            "postgres",
			Password:        "",
			Name:            "boilerplate",
			SSLMode:         "disable",
			MaxOpenConns:    25,
			MaxIdleConns:    25,
			ConnMaxLifetime: 300,
			ConnMaxIdleTime: 300,
		},
		Redis: RedisConfig{
			Address: "localhost:6379",
		},
		Integration: IntegrationConfig{
			ResendAPIKey: "local-dev-key",
		},
		Auth: AuthConfig{
			SecretKey: "local-dev-secret",
		},
		Observability: DefaultObservabilityConfig(),
	}
}

// mapEnvKey maps DISKFORGE_* (or legacy BOILERPLATE_*) environment variables into koanf dot paths
// while preserving snake_case field names (e.g. DISKFORGE_SERVER_READ_TIMEOUT -> server.read_timeout).
func mapEnvKey(prefix string) func(string) string {
	return func(s string) string {
		key := strings.ToLower(strings.TrimPrefix(s, prefix))
		for _, section := range []string{
			"observability_health_checks_",
			"observability_new_relic_",
			"observability_logging_",
			"observability_",
			"integration_",
			"database_",
			"primary_",
			"server_",
			"redis_",
			"auth_",
		} {
			if strings.HasPrefix(key, section) {
				dotPrefix := strings.ReplaceAll(strings.TrimSuffix(section, "_"), "_", ".") + "."
				return dotPrefix + strings.TrimPrefix(key, section)
			}
		}
		return key
	}
}

// LoadConfig loads configuration from DISKFORGE_* environment variables (with legacy BOILERPLATE_*
// fallback and .env if present), overlays them onto local-friendly defaults, validates all
// required fields, and returns the Config.
func LoadConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load .env file: %w", err)
	}

	k := koanf.New(".")
	if err := k.Load(env.Provider("BOILERPLATE_", ".", mapEnvKey("BOILERPLATE_")), nil); err != nil {
		return nil, fmt.Errorf("load legacy environment config: %w", err)
	}
	if err := k.Load(env.Provider("DISKFORGE_", ".", mapEnvKey("DISKFORGE_")), nil); err != nil {
		return nil, fmt.Errorf("load environment config: %w", err)
	}

	mainConfig := defaultConfig()
	if err := k.Unmarshal("", mainConfig); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if mainConfig.Observability == nil {
		mainConfig.Observability = DefaultObservabilityConfig()
	}
	if mainConfig.Observability.Logging.FilePath == "" {
		mainConfig.Observability.Logging.FilePath = "logs/maintenance.log"
	}
	if mainConfig.Observability.ServiceName == "" {
		mainConfig.Observability.ServiceName = "diskforge"
	}
	mainConfig.Observability.Environment = mainConfig.Primary.Env

	validate := validator.New()
	if err := validate.Struct(mainConfig); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	portNum, err := strconv.Atoi(mainConfig.Server.Port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, fmt.Errorf("invalid server port %q: must be between 1 and 65535", mainConfig.Server.Port)
	}
	if mainConfig.Database.MaxIdleConns > mainConfig.Database.MaxOpenConns {
		return nil, fmt.Errorf("database max_idle_conns (%d) cannot exceed max_open_conns (%d)", mainConfig.Database.MaxIdleConns, mainConfig.Database.MaxOpenConns)
	}
	if mainConfig.Primary.Env == "production" && !mainConfig.Primary.Standalone {
		if mainConfig.Auth.SecretKey == "local-dev-secret" || mainConfig.Integration.ResendAPIKey == "local-dev-key" {
			return nil, fmt.Errorf("production non-standalone mode requires non-default auth.secret_key and integration.resend_api_key")
		}
	}

	if err := mainConfig.Observability.Validate(); err != nil {
		return nil, fmt.Errorf("invalid observability config: %w", err)
	}

	return mainConfig, nil
}

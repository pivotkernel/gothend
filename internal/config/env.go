package config

import (
	"go.uber.org/zap/zapcore"
)

const (
	Development string = "development"
	Master      string = "master"
	Testing     string = "testing"
	Production  string = "production"
)

type AdminConfig struct {
	Enable   bool
	BasePath string

	// Pprof mounts the net/http/pprof endpoints under the admin prefix,
	// including the goroutineleak profile that went GA in Go 1.27.
	// Off by default: the profiles expose stack traces, command line, and
	// memory contents, so the admin prefix must be access-controlled first.
	Pprof bool
}

type APIVersioning struct {
	Enable   bool
	BasePath string
}

type APIConfig struct {
	BasePath string
	Admin    AdminConfig
	V1       APIVersioning
}

type MattermostConfig struct {
	WebhookURL string
	Channel    string // optional: override the webhook's default channel
}

type GraphQLConfig struct {
	Enable     bool
	Playground bool
}

type Config struct {
	GraphQL    GraphQLConfig
	GRPC       GRPCConfig
	App        *App
	DB         *DB
	Redis      *Redis
	API        APIConfig
	Logger     *logger
	Mattermost *MattermostConfig
}

type GRPCConfig struct {
	Enable     bool
	Host       string
	Port       int
	Reflection bool
}

type (
	App struct {
		Host        string
		Port        int
		Name        string
		Environment string
	}

	DB struct {
		PostgreSQL *PostgreSQL
	}

	Redis struct {
		Host           string
		Port           int
		Password       string
		DB             int
		PoolSize       int
		MaxIdleConns   int
		MaxActiveConns int
		IdleTimeout    int
	}

	PostgreSQL struct {
		Host             string
		Port             int
		User             string
		Password         string
		Database         string
		SSLMode          string
		MaxIdleConns     int
		MaxOpenConns     int
		MaxLifetimeConns int
	}

	logger struct {
		TimeFormat string
		Level      zapcore.Level
		Prettier   bool
	}
)

func New() *Config {
	defaultEnvPath := getEnv("APP_ENV_PATH", ".env")

	// Load the configuration from the .env.* file
	env := getEnv("APP_ENV", "development")
	envPath := defaultEnvPath + "." + env

	// Load base .env plus environment-specific file (if present)
	loadEnvFile(defaultEnvPath, envPath)

	return &Config{
		GraphQL: GraphQLConfig{
			Enable:     getEnvAsBool("GRAPHQL_ENABLE", false),
			Playground: getEnvAsBool("GRAPHQL_PLAYGROUND_ENABLE", false),
		},
		GRPC: GRPCConfig{
			Enable:     getEnvAsBool("GRPC_ENABLE", false),
			Host:       getEnv("GRPC_HOST", "localhost"),
			Port:       getEnvAsInt("GRPC_PORT", 50051),
			Reflection: getEnvAsBool("GRPC_REFLECTION_ENABLE", false),
		},
		App: &App{
			Host:        getEnv("APP_HOST", "localhost"),
			Port:        getEnvAsInt("APP_PORT", 3000),
			Name:        getEnv("APP_NAME", "gothend"),
			Environment: getEnv("APP_ENV", "development"),
		},
		DB: &DB{
			PostgreSQL: &PostgreSQL{
				Host:             getEnv("POSTGRESQL_DB_HOST", "localhost"),
				Port:             getEnvAsInt("POSTGRESQL_DB_PORT", 5432),
				User:             getEnv("POSTGRESQL_DB_USER", "gothend"),
				Password:         getEnv("POSTGRESQL_DB_PASSWORD", "gothend"),
				Database:         getEnv("POSTGRESQL_DB_NAME", "gothend"),
				SSLMode:          getEnv("POSTGRESQL_DB_SSL_MODE", "disable"),
				MaxIdleConns:     getEnvAsInt("POSTGRESQL_DB_MAX_IDLE_CONNECTIONS", 10),
				MaxOpenConns:     getEnvAsInt("POSTGRESQL_DB_MAX_OPEN_CONNECTIONS", 100),
				MaxLifetimeConns: getEnvAsInt("POSTGRESQL_DB_MAX_LIFETIME_CONNECTIONS", 7200),
			},
		},
		Redis: &Redis{
			Host:           getEnv("REDIS_HOST", "localhost"),
			Port:           getEnvAsInt("REDIS_PORT", 6379),
			Password:       getEnv("REDIS_PASSWORD", ""),
			DB:             getEnvAsInt("REDIS_DB", 0),
			PoolSize:       getEnvAsInt("REDIS_POOL_SIZE", 10),
			MaxIdleConns:   getEnvAsInt("REDIS_MAX_IDLE_CONNECTIONS", 10),
			MaxActiveConns: getEnvAsInt("REDIS_MAX_ACTIVE_CONNECTIONS", 64),
			IdleTimeout:    getEnvAsInt("REDIS_IDLE_TIMEOUT", 240), // in seconds
		},
		API: APIConfig{
			BasePath: getEnv("API_BASE_PATH", "/api"),
			Admin: AdminConfig{
				Enable:   getEnvAsBool("API_ADMIN_ENABLE", true),
				BasePath: getEnv("API_ADMIN_BASE_PATH", "/admin"),
				Pprof:    getEnvAsBool("API_ADMIN_PPROF_ENABLE", false),
			},
			V1: APIVersioning{
				Enable:   getEnvAsBool("API_V1_ENABLE", true),
				BasePath: getEnv("API_V1_BASE_PATH", "/v1"),
			},
		},
		Logger: &logger{
			TimeFormat: getEnv("LOGGER_TIME_FORMAT", "2006-01-02 15:04:05"),
			Level:      zapcore.Level(getEnvAsInt("LOGGER_LEVEL", int(zapcore.InfoLevel))),
			Prettier:   getEnvAsBool("LOGGER_PRETTIER", true),
		},
		Mattermost: &MattermostConfig{
			WebhookURL: getEnv("MATTERMOST_WEBHOOK_URL", ""),
			Channel:    getEnv("MATTERMOST_CHANNEL", ""),
		},
	}
}

func (c Config) IsDev() bool {
	return c.App.Environment == Development
}

func (c Config) IsMaster() bool {
	return c.App.Environment == Master
}

func (c Config) IsTesting() bool {
	return c.App.Environment == Testing
}

func (c Config) IsProd() bool {
	return c.App.Environment == Production
}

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

// APIConfig holds the HTTP mount points the framework owns. Services mount
// their own API groups beneath BasePath with router.APIModule.
type APIConfig struct {
	BasePath string
	Admin    AdminConfig
}

type MattermostConfig struct {
	WebhookURL string
	Channel    string // optional: override the webhook's default channel
}

// WebSocketConfig configures the WebSocket endpoint mounted by wsserver.
type WebSocketConfig struct {
	// Enable is read by services to gate gothend.WebSocket(); including the
	// option is what mounts the endpoint.
	Enable bool

	// Path is the endpoint, relative to API.BasePath.
	Path string

	// AllowedOrigins lists host patterns (e.g. "app.example.com",
	// "*.example.com") permitted to open a socket from a browser. Empty means
	// same-origin only — cross-site WebSocket hijacking is not opt-out.
	AllowedOrigins []string
}

type GraphQLConfig struct {
	Enable     bool
	Playground bool
}

type Config struct {
	GraphQL    GraphQLConfig
	GRPC       GRPCConfig
	WebSocket  WebSocketConfig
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

// New loads .env and .env.<APP_ENV> (when present) into the process
// environment, then reads the framework configuration from it.
//
// Credentials have no defaults: a store whose Module is included fails at boot
// when its required variables are missing, instead of silently connecting with
// a guessable fallback. Service-specific settings are read with GetEnv,
// GetEnvAsInt and GetEnvAsBool after New has loaded the files.
func New() *Config {
	defaultEnvPath := GetEnv("APP_ENV_PATH", ".env")

	// Load the configuration from the .env.* file
	env := GetEnv("APP_ENV", "development")
	envPath := defaultEnvPath + "." + env

	// Load base .env plus environment-specific file (if present)
	loadEnvFile(defaultEnvPath, envPath)

	return &Config{
		GraphQL: GraphQLConfig{
			Enable:     GetEnvAsBool("GRAPHQL_ENABLE", false),
			Playground: GetEnvAsBool("GRAPHQL_PLAYGROUND_ENABLE", false),
		},
		WebSocket: WebSocketConfig{
			Enable:         GetEnvAsBool("WS_ENABLE", false),
			Path:           GetEnv("WS_PATH", "/ws"),
			AllowedOrigins: GetEnvAsList("WS_ALLOWED_ORIGINS", nil),
		},
		GRPC: GRPCConfig{
			Enable:     GetEnvAsBool("GRPC_ENABLE", false),
			Host:       GetEnv("GRPC_HOST", "localhost"),
			Port:       GetEnvAsInt("GRPC_PORT", 50051),
			Reflection: GetEnvAsBool("GRPC_REFLECTION_ENABLE", false),
		},
		App: &App{
			Host:        GetEnv("APP_HOST", "localhost"),
			Port:        GetEnvAsInt("APP_PORT", 3000),
			Name:        GetEnv("APP_NAME", "service"),
			Environment: GetEnv("APP_ENV", "development"),
		},
		DB: &DB{
			PostgreSQL: &PostgreSQL{
				Host:             GetEnv("POSTGRESQL_DB_HOST", "localhost"),
				Port:             GetEnvAsInt("POSTGRESQL_DB_PORT", 5432),
				User:             GetEnv("POSTGRESQL_DB_USER", ""),
				Password:         GetEnv("POSTGRESQL_DB_PASSWORD", ""),
				Database:         GetEnv("POSTGRESQL_DB_NAME", ""),
				SSLMode:          GetEnv("POSTGRESQL_DB_SSL_MODE", "disable"),
				MaxIdleConns:     GetEnvAsInt("POSTGRESQL_DB_MAX_IDLE_CONNECTIONS", 10),
				MaxOpenConns:     GetEnvAsInt("POSTGRESQL_DB_MAX_OPEN_CONNECTIONS", 100),
				MaxLifetimeConns: GetEnvAsInt("POSTGRESQL_DB_MAX_LIFETIME_CONNECTIONS", 7200),
			},
		},
		Redis: &Redis{
			Host:           GetEnv("REDIS_HOST", "localhost"),
			Port:           GetEnvAsInt("REDIS_PORT", 6379),
			Password:       GetEnv("REDIS_PASSWORD", ""),
			DB:             GetEnvAsInt("REDIS_DB", 0),
			PoolSize:       GetEnvAsInt("REDIS_POOL_SIZE", 10),
			MaxIdleConns:   GetEnvAsInt("REDIS_MAX_IDLE_CONNECTIONS", 10),
			MaxActiveConns: GetEnvAsInt("REDIS_MAX_ACTIVE_CONNECTIONS", 64),
			IdleTimeout:    GetEnvAsInt("REDIS_IDLE_TIMEOUT", 240), // in seconds
		},
		API: APIConfig{
			BasePath: GetEnv("API_BASE_PATH", "/api"),
			Admin: AdminConfig{
				Enable:   GetEnvAsBool("API_ADMIN_ENABLE", true),
				BasePath: GetEnv("API_ADMIN_BASE_PATH", "/admin"),
				Pprof:    GetEnvAsBool("API_ADMIN_PPROF_ENABLE", false),
			},
		},
		Logger: &logger{
			TimeFormat: GetEnv("LOGGER_TIME_FORMAT", "2006-01-02 15:04:05"),
			Level:      zapcore.Level(GetEnvAsInt("LOGGER_LEVEL", int(zapcore.InfoLevel))),
			Prettier:   GetEnvAsBool("LOGGER_PRETTIER", true),
		},
		Mattermost: &MattermostConfig{
			WebhookURL: GetEnv("MATTERMOST_WEBHOOK_URL", ""),
			Channel:    GetEnv("MATTERMOST_CHANNEL", ""),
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

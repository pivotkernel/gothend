package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// getEnv returns the value of an environment variable or a fallback value.
func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}

	return fallback
}

// getEnvAsInt returns the value of an environment variable as an integer or a fallback value.
func getEnvAsInt(key string, fallback int) int {
	if value, ok := os.LookupEnv(key); ok {
		intValue, err := strconv.Atoi(value)
		if err == nil {
			return intValue
		}
	}

	return fallback
}

func getEnvAsBool(key string, fallback bool) bool {
	if value, ok := os.LookupEnv(key); ok {
		boolValue, err := strconv.ParseBool(value)
		if err == nil {
			return boolValue
		}
	}

	return fallback
}

// loadEnvFile loads an env file if present; missing files are ignored.
func loadEnvFile(paths ...string) {
	if len(paths) == 0 {
		return
	}

	for _, p := range paths {
		if err := godotenv.Load(p); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				fmt.Printf("Environment file not found (%s), skipping\n", p)
				continue
			}

			fmt.Printf("Warning: failed to load environment file (%s): %v\n", p, err)
		}
	}
}

// ParseAddr splits "host:port" on the last colon, so IPv6 literals keep their
// inner colons. strings.CutLast is new in Go 1.27.
func ParseAddr(raw string) (host, port string) {
	host, port, _ = strings.CutLast(raw, ":")
	return host, port
}

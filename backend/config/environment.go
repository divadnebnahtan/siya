package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type OsmAnd struct {
	Address         string
	MaxBodyBytes    int64
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
}

type Environment struct {
	DatabaseURL            string
	PostgresStartupTimeout time.Duration
	OsmAnd                 OsmAnd
}

func defaultEnv() Environment {
	return Environment{
		PostgresStartupTimeout: 10 * time.Second,
		OsmAnd: OsmAnd{
			Address:         ":5055",
			MaxBodyBytes:    16 << 10, // 16 KB
			ReadTimeout:     10 * time.Second,
			WriteTimeout:    10 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
	}
}

// process environment > .env > hardcoded defaults > error
func Load(ctx context.Context) (Environment, error) {
	err := ctx.Err()
	if err != nil {
		return Environment{}, fmt.Errorf("load settings: %w", err)
	}

	data, err := os.ReadFile(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Environment{}, fmt.Errorf("read .env: %w", err)
	}

	err = ctx.Err()
	if err != nil {
		return Environment{}, fmt.Errorf("load settings after reading .env: %w", err)
	}

	settings, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		// parser errors can contain passwords
		return Environment{}, errors.New("parse .env: invalid dotenv syntax")
	}
	return resolve(settings)
}

func resolve(settings map[string]string) (Environment, error) {
	env := defaultEnv()

	databaseURL, exists := lookup(settings, "DATABASE_URL")
	if !exists || strings.TrimSpace(databaseURL) == "" {
		return Environment{}, errors.New("DATABASE_URL is required")
	}
	env.DatabaseURL = databaseURL

	if address, exists := lookup(settings, "OSMAND_ADDRESS"); exists {
		if strings.TrimSpace(address) == "" {
			return Environment{}, errors.New("OSMAND_ADDRESS must not be blank")
		}
		env.OsmAnd.Address = address
	}

	if value, exists := lookup(settings, "OSMAND_MAX_BODY_BYTES"); exists {
		limit, err := strconv.ParseInt(value, 10, 64)
		if err != nil || limit <= 0 {
			return Environment{}, errors.New("OSMAND_MAX_BODY_BYTES must be a positive integer")
		}
		env.OsmAnd.MaxBodyBytes = limit
	}

	for _, setting := range []struct {
		key   string
		value *time.Duration
	}{
		{"POSTGRES_STARTUP_TIMEOUT", &env.PostgresStartupTimeout},
		{"OSMAND_READ_TIMEOUT", &env.OsmAnd.ReadTimeout},
		{"OSMAND_WRITE_TIMEOUT", &env.OsmAnd.WriteTimeout},
		{"OSMAND_SHUTDOWN_TIMEOUT", &env.OsmAnd.ShutdownTimeout},
	} {
		value, exists := lookup(settings, setting.key)
		if !exists {
			continue
		}
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return Environment{}, fmt.Errorf("%s must be a positive duration (for example, 10s)", setting.key)
		}
		*setting.value = duration
	}

	return env, nil
}

func lookup(settings map[string]string, key string) (string, bool) {
	value, exists := os.LookupEnv(key)
	if exists {
		return value, true
	}
	value, exists = settings[key]
	return value, exists
}

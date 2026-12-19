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

type Postgres struct {
	Address        string
	StartupTimeout time.Duration
}

type Environment struct {
	OsmAnd   OsmAnd
	Postgres Postgres
}

func defaultEnv() Environment {
	return Environment{
		OsmAnd: OsmAnd{
			Address:         ":5055",
			MaxBodyBytes:    16 << 10, // 16 KB
			ReadTimeout:     10 * time.Second,
			WriteTimeout:    10 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Postgres: Postgres{
			StartupTimeout: 10 * time.Second,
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
		// parser errors can contain secrets
		return Environment{}, errors.New("parse .env: invalid dotenv syntax")
	}
	return resolve(settings)
}

func resolve(settings map[string]string) (Environment, error) {
	env := defaultEnv()

	postgresAddress, exists := lookup(settings, "POSTGRES_ADDRESS")
	if !exists || strings.TrimSpace(postgresAddress) == "" {
		return Environment{}, errors.New("POSTGRES_ADDRESS is required")
	}
	env.Postgres.Address = postgresAddress

	osmAndAddress, exists := lookup(settings, "OSMAND_ADDRESS")
	if exists {
		if strings.TrimSpace(osmAndAddress) == "" {
			return Environment{}, errors.New("OSMAND_ADDRESS must not be blank")
		}
		env.OsmAnd.Address = osmAndAddress
	}

	osmAndMaxBodyBytes, exists := lookup(settings, "OSMAND_MAX_BODY_BYTES")
	if exists {
		limit, err := strconv.ParseInt(osmAndMaxBodyBytes, 10, 64)
		if err != nil || limit <= 0 {
			return Environment{}, errors.New("OSMAND_MAX_BODY_BYTES must be a positive integer")
		}
		env.OsmAnd.MaxBodyBytes = limit
	}

	for _, setting := range []struct {
		key   string
		value *time.Duration
	}{
		{"POSTGRES_STARTUP_TIMEOUT", &env.Postgres.StartupTimeout},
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

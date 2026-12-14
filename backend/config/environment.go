package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// WHEN socket stream is unavailable
const PollInterval = 10 * time.Second

// prevents tight reconnect loop
const SocketRetryInterval = 2 * time.Second

const SocketKeepAliveInterval = 20 * time.Second

const SocketIdleTimeout = 60 * time.Second

const SocketWriteTimeout = 5 * time.Second

const SocketHandshakeTimeout = 5 * time.Second

type Environment struct {
	TraccarBaseURL  string
	TraccarEmail    string
	TraccarPassword string
}

// reads settings from .env
// real process environment variables take precedence
func Load() (Environment, error) {
	// godotenv.Read parses the file without changing the process environment.
	settings, err := godotenv.Read(".env")
	if err != nil {
		return Environment{}, fmt.Errorf("load .env: %w", err)
	}

	env := Environment{
		TraccarBaseURL:  lookup(settings, "TRACCAR_BASE_URL"),
		TraccarEmail:    lookup(settings, "TRACCAR_EMAIL"),
		TraccarPassword: lookup(settings, "TRACCAR_PASSWORD"),
	}

	for _, setting := range []struct{ name, value string }{
		{"TRACCAR_BASE_URL", env.TraccarBaseURL},
		{"TRACCAR_EMAIL", env.TraccarEmail},
		{"TRACCAR_PASSWORD", env.TraccarPassword},
	} {
		if setting.value == "" {
			return Environment{}, fmt.Errorf("%s is required", setting.name)
		}
	}

	if strings.Contains(env.TraccarEmail, ":") {
		return Environment{}, fmt.Errorf("TRACCAR_EMAIL cannot contain a colon")
	}

	return env, nil
}

func lookup(settings map[string]string, key string) string {
	value, exists := os.LookupEnv(key)
	if exists {
		return value
	}
	return settings[key]
}

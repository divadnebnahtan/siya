package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/joho/godotenv"
)

type Timing struct {
	PollInterval            time.Duration // WHEN socket stream is unavailable
	HTTPTimeout             time.Duration
	SocketRetryInterval     time.Duration // prevents tight reconnect loop
	SocketKeepAliveInterval time.Duration
	SocketIdleTimeout       time.Duration
	SocketWriteTimeout      time.Duration
	SocketHandshakeTimeout  time.Duration
}

func DefaultTiming() Timing {
	return Timing{
		PollInterval:            10 * time.Second,
		HTTPTimeout:             10 * time.Second,
		SocketRetryInterval:     2 * time.Second,
		SocketKeepAliveInterval: 20 * time.Second,
		SocketIdleTimeout:       60 * time.Second,
		SocketWriteTimeout:      5 * time.Second,
		SocketHandshakeTimeout:  5 * time.Second,
	}
}

type Environment struct {
	TraccarBaseURL  string
	TraccarEmail    string
	TraccarPassword string
	Timing
}

// process env vars > .env > defaults > error
func Load() (Environment, error) {
	data, err := os.ReadFile(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Environment{}, fmt.Errorf("read .env: %w", err)
	}

	settings, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		// DON'T PRINT THIS ERROR
		// can contain raw values like passwords!!!
		return Environment{}, errors.New("parse .env: invalid dotenv syntax")
	}
	return resolve(settings)
}

func resolve(settings map[string]string) (Environment, error) {
	env := Environment{Timing: DefaultTiming()}
	for _, setting := range []struct {
		key   string
		value *string
	}{
		{"TRACCAR_BASE_URL", &env.TraccarBaseURL},
		{"TRACCAR_EMAIL", &env.TraccarEmail},
		{"TRACCAR_PASSWORD", &env.TraccarPassword},
	} {
		value, _ := lookup(settings, setting.key)
		if strings.TrimSpace(value) == "" {
			return Environment{}, fmt.Errorf("%s is required", setting.key)
		}
		*setting.value = value
	}

	baseURL, err := NormalizeTraccarBaseURL(env.TraccarBaseURL)
	if err != nil {
		return Environment{}, fmt.Errorf("TRACCAR_BASE_URL: %w", err)
	}
	env.TraccarBaseURL = baseURL

	if strings.Contains(env.TraccarEmail, ":") || strings.ContainsFunc(env.TraccarEmail, unicode.IsSpace) || strings.ContainsFunc(env.TraccarEmail, unicode.IsControl) {
		return Environment{}, errors.New("TRACCAR_EMAIL must not contain colons, whitespace, or control characters")
	}

	for _, setting := range []struct {
		key   string
		value *time.Duration
	}{
		{"TRACCAR_POLL_INTERVAL", &env.PollInterval},
		{"TRACCAR_HTTP_TIMEOUT", &env.HTTPTimeout},
		{"TRACCAR_SOCKET_RETRY_INTERVAL", &env.SocketRetryInterval},
		{"TRACCAR_SOCKET_KEEP_ALIVE_INTERVAL", &env.SocketKeepAliveInterval},
		{"TRACCAR_SOCKET_IDLE_TIMEOUT", &env.SocketIdleTimeout},
		{"TRACCAR_SOCKET_WRITE_TIMEOUT", &env.SocketWriteTimeout},
		{"TRACCAR_SOCKET_HANDSHAKE_TIMEOUT", &env.SocketHandshakeTimeout},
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

	if env.SocketKeepAliveInterval >= env.SocketIdleTimeout {
		return Environment{}, errors.New("TRACCAR_SOCKET_KEEP_ALIVE_INTERVAL must be shorter than TRACCAR_SOCKET_IDLE_TIMEOUT")
	}
	return env, nil
}

func NormalizeTraccarBaseURL(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || strings.ContainsFunc(baseURL, unicode.IsSpace) || strings.Contains(baseURL, "#") ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.Opaque != "" || parsed.RawQuery != "" || parsed.ForceQuery {
		return "", errors.New("must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}

	if strings.HasPrefix(parsed.Host, "[") || strings.Contains(parsed.Hostname(), ":") {
		address, err := netip.ParseAddr(parsed.Hostname())
		if err != nil || !address.Is6() || !strings.HasPrefix(parsed.Host, "[") {
			return "", errors.New("IPv6 hosts must be valid addresses enclosed in brackets")
		}
	}

	port := parsed.Port()
	if port != "" || strings.HasSuffix(parsed.Host, ":") {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return "", errors.New("port must be between 1 and 65535")
		}
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func lookup(settings map[string]string, key string) (string, bool) {
	value, exists := os.LookupEnv(key)
	if exists {
		return value, true
	}
	value, exists := settings[key]
	return value, exists
}

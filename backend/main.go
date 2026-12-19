package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/divadnebnahtan/siya/backend/osmand"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx)

	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	env, err := config.Load(ctx)
	if err != nil {
		return fmt.Errorf("load backend configuration: %w", err)
	}

	pool, err := connectPostgres(ctx, env.DatabaseURL, env.PostgresStartupTimeout)
	if err != nil {
		return fmt.Errorf("start backend: %w", err)
	}
	defer pool.Close()

	log.Print("Connected to PostgreSQL")

	err = osmand.RunOsmAndServer(ctx, env.OsmAnd)
	if err != nil {
		return fmt.Errorf("run OsmAnd server: %w", err)
	}

	return nil
}

func connectPostgres(ctx context.Context, databaseURL string, startupTimeout time.Duration) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// malformed connection strings can expose secrets
		return nil, errors.New("invalid PostgreSQL configuration in DATABASE_URL")
	}

	if poolConfig.ConnConfig.ConnectTimeout <= 0 || poolConfig.ConnConfig.ConnectTimeout > startupTimeout {
		poolConfig.ConnConfig.ConnectTimeout = startupTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}

	return pool, nil
}

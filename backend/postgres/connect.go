package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ConnectPostgres(ctx context.Context, settings config.Postgres) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(settings.Address)
	if err != nil {
		// malformed connection errors can contain secrets
		return nil, errors.New("invalid PostgreSQL configuration in DATABASE_URL")
	}

	if poolConfig.ConnConfig.ConnectTimeout <= 0 || poolConfig.ConnConfig.ConnectTimeout > settings.StartupTimeout {
		poolConfig.ConnConfig.ConnectTimeout = settings.StartupTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, settings.StartupTimeout)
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

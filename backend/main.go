package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/divadnebnahtan/siya/backend/osmand"
	"github.com/divadnebnahtan/siya/backend/postgres"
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

	pool, err := postgres.ConnectPostgres(ctx, env.Postgres)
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

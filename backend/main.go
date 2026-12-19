package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/divadnebnahtan/siya/backend/osmand"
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

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	err := osmand.RunOsmAndServer(ctx)

	return err
}

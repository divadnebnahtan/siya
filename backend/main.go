package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/divadnebnahtan/siya/backend/state"
	"github.com/divadnebnahtan/siya/backend/traccar"
)

type logger struct{ writer io.Writer }

func (l logger) Write(p []byte) (n int, err error) {
	prefix := fmt.Sprintf("[%s] ", time.Now().Format(time.TimeOnly))
	bytes := []byte(prefix)

	result := append(bytes, p...)

	return l.writer.Write(result)
}

func main() {
	fmt.Println("EXECUTION STARTED.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx, logger{os.Stdout}, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out, log io.Writer) error {
	if ctx.Err() != nil {
		return nil
	}
	env, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	client, err := traccar.NewClientFromEnvironment(env)
	if err != nil {
		return fmt.Errorf("configure Traccar client: %w", err)
	}

	// cancel() cancels this child context (and its children) even if parent (main) isn't cancelled yet
	ctx, cancel := context.WithCancel(ctx)
	// counter of active background goroutines
	// ensures run doesn't return until all goroutines have exited
	var workers sync.WaitGroup
	defer func() {
		cancel()       // tells workers to stop
		workers.Wait() // waits until they actually do
	}()

	// unbuffered channel
	// - makes bg fetch hand off channel output directly when main selects
	// - i.e. send and receive always blocks until both have happened
	// previously restUpdates had buffer 1
	// - remaining sent update after select loop exited could occupy buffer and block forever (no more reads)
	// - context allows child functions to abort when the parent context exits
	socketUpdates := make(chan traccar.LocationUpdate)
	restUpdates := make(chan traccar.LocationUpdate)

	poll := time.NewTimer(0) // fetch right away instead of waiting for poll interval
	defer poll.Stop()

	// store has a mutex inside it
	// keep only one instance
	// pass pointers when updating it
	var store state.Store
	// serialises values into JSON written to out (e.g. Stdout)
	encoder := json.NewEncoder(out)
	// returns current data and a channel that closes on the next change
	_, changed := store.Snapshot()

	// state flags to coordinate REST and websocket
	// streamStarted: ensures stream only launched once
	// socketUpdating: true while websocket stream is active
	// restUpdating: true while background REST fetch in flight
	var streamStarted, socketUpdating, restUpdating bool

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-poll.C:
			// .C is the timer's channel
			restUpdating = true
			// fetch in bg so loop isn't blocked
			// resolves to next case
			// workers.Go registers in WG so workers.Wait on exit knows to wait for this
			workers.Go(func() {
				update := client.FetchLocations(ctx)
				select {
				case restUpdates <- update:
				case <-ctx.Done(): // stops waiting on restUpdates being ready-to-receive when context is done
				}
			})

		case update := <-restUpdates:
			if ctx.Err() != nil {
				return nil
			}
			restUpdating = false
			// start stream only after first refresh
			if !streamStarted {
				streamStarted = true
				workers.Go(func() {
					traccar.StreamLocations(ctx, client, env, socketUpdates)
				})
			}

			// can ignore rest update (older) if receiving socket updates
			if socketUpdating {
				continue
			}

			// write fetched REST info to store
			err := store.ApplyTraccarUpdate(update, false)
			if err != nil {
				// only exits loop if logging fails
				_, err := fmt.Fprintf(log, "refresh locations: %v\n", err)
				if err != nil {
					return fmt.Errorf("write refresh log: %w", err)
				}
			} else {
				changed, err = writeSnapshot(&store, encoder)
				if err != nil {
					// should abort if writing output fails
					return err
				}
			}

			poll.Reset(env.PollInterval)

		case update := <-socketUpdates:
			if ctx.Err() != nil {
				return nil
			}
			// error from websocket
			if update.Err != nil {
				_, err := fmt.Fprintf(log, "Traccar stream: %v\n", update.Err)
				if err != nil {
					return fmt.Errorf("write stream log: %w", err)
				}

				// return to polling mode
				if socketUpdating && !restUpdating {
					poll.Reset(0)
				}

				socketUpdating = false
				continue
			}

			// write streamed update to store
			// applyLocations > store.Upsert > close(changed)
			err := store.ApplyTraccarUpdate(update, true)
			if err != nil {
				_, err := fmt.Fprintf(log, "refresh streamed locations: %v\n", err)
				if err != nil {
					return fmt.Errorf("write streamed refresh log: %w", err)
				}
			} else {
				// only set to true after the first stream request (triggered after a successful REST) is successful
				// ORDER: startup -> REST req -> REST resp -> socket req -> socket resp -> stop REST
				// also allows stream to come back online after error
				socketUpdating = true
				poll.Stop()
			}

			// stream update can change snapshot even if some positions rejected or error
			select {
			case <-changed:
				changed, err = writeSnapshot(&store, encoder)
				if err != nil {
					return err
				}
			default:
			}
		}
	}
}

// reads the latest state from store and writes as JSON to encoder
func writeSnapshot(store *state.Store, encoder *json.Encoder) (<-chan struct{}, error) {
	locations, changed := store.Snapshot()
	err := encoder.Encode(locations)
	if err != nil {
		return nil, fmt.Errorf("write locations: %w", err)
	}
	// Upsert makes a fresh channel for future updates
	return changed, nil
}

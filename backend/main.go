package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/divadnebnahtan/siya/backend/state"
	"github.com/divadnebnahtan/siya/backend/traccar"
)

func main() {
	// listen for terminal sigs signals
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)

	err := run(sigs, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(sigs <-chan os.Signal, out, log io.Writer) error {
	env, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	client, err := traccar.NewClientFromEnvironment(env)
	if err != nil {
		return fmt.Errorf("configure Traccar client: %w", err)
	}

	// empty struct for pure signalling
	done := make(chan struct{})
	defer close(done)

	// unbuffered for updates from websocket stream
	socketUpdates := make(chan traccar.LocationUpdate)
	// buffered for one off REST updates
	// cap 1 lets a bg fetch send its result without blocking
	// even if main loop is not reading then
	restUpdates := make(chan traccar.LocationUpdate, 1)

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
		case <-sigs:
			return nil

		case <-poll.C:
			// .C is the timer's channel
			restUpdating = true
			// fetch in bg so loop isn't blocked
			// resolves to next case
			go func() { restUpdates <- client.FetchLocations() }()

		case update := <-restUpdates:
			restUpdating = false
			// start stream only after first refresh
			if !streamStarted {
				streamStarted = true
				go traccar.StreamLocations(client, env, done, socketUpdates)
			}
			// can ignore rest update (older) if receiving socket updates
			if socketUpdating {
				continue
			}

			// write fetched REST info to store
			err := store.ApplyTraccarUpdate(update, false)
			if err != nil {
				// logs error but doesn't exit loop
				fmt.Fprintf(log, "refresh locations: %v\n", err)
			} else {
				changed, err = writeSnapshot(&store, encoder)
				if err != nil {
					// should abort if writing output fails
					return err
				}
			}

			poll.Reset(config.PollInterval)

		case update := <-socketUpdates:
			// error from websocket
			if update.Err != nil {
				fmt.Fprintf(log, "Traccar stream: %v\n", update.Err)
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
				fmt.Fprintf(log, "refresh streamed locations: %v\n", err)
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

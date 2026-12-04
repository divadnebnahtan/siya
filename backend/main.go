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

const pollInterval = 10 * time.Second

func main() {
	stop := make(chan os.Signal, 1)

	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)

	err := run(stop, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(stop <-chan os.Signal, out, log io.Writer) error {
	env, err := config.Load()
	if err != nil {
		return err
	}

	client, err := traccar.NewClient(env.TraccarBaseURL, env.GetAuthString())
	if err != nil {
		return fmt.Errorf("configure Traccar client: %w", err)
	}

	var store state.Store
	encoder := json.NewEncoder(out)
	_, changed := store.Snapshot()

	writeSnapshot := func() error {
		locations, nextChange := store.Snapshot()
		changed = nextChange

		if err := encoder.Encode(locations); err != nil {
			return fmt.Errorf("write locations: %w", err)
		}

		return nil
	}

	done := make(chan struct{})
	defer close(done)

	messages := make(chan locationUpdate)
	refreshes := make(chan locationUpdate, 1)
	timer := time.NewTimer(0)

	defer timer.Stop()

	var streaming, refreshing, startedStream bool

	for {
		select {
		case <-stop:
			return nil

		case <-timer.C:
			refreshing = true
			go func() { refreshes <- fetchLocations(client) }()

		case result := <-refreshes:
			refreshing = false
			if !startedStream {
				startedStream = true
				go streamLocations(client, env, done, messages)
			}

			if streaming {
				continue
			}

			err := result.err
			if err == nil {
				err = applyLocations(&store, result.update.Devices, result.update.Positions, result.receivedAt, false)
			}

			if err != nil {
				fmt.Fprintf(log, "refresh locations: %v\n", err)
			} else if err := writeSnapshot(); err != nil {
				return err
			}

			timer.Reset(pollInterval)

		case message := <-messages:
			if message.err != nil {
				fmt.Fprintf(log, "Traccar stream: %v\n", message.err)
				if streaming {
					streaming = false
					if !refreshing {
						timer.Reset(0)
					}
				}
				continue
			}

			if err := applyLocations(&store, message.update.Devices, message.update.Positions, message.receivedAt, true); err != nil {
				fmt.Fprintf(log, "refresh streamed locations: %v\n", err)
				continue
			}

			if !streaming {
				streaming = true
				timer.Stop()
			}

			select {
			case <-changed:
				if err := writeSnapshot(); err != nil {
					return err
				}
			default:
			}
		}
	}
}

func fetchLocations(client *traccar.Client) locationUpdate {
	devices, err := client.GetDevices(traccar.GetDevicesRequest{})
	if err != nil {
		return locationUpdate{err: err}
	}

	positions, err := client.GetPositions(traccar.GetPositionsRequest{})
	if err != nil {
		return locationUpdate{err: err}
	}

	return locationUpdate{
		update:     traccar.SocketUpdate{Devices: devices, Positions: positions},
		receivedAt: time.Now(),
	}
}

func applyLocations(store *state.Store, devices []traccar.Device, positions []traccar.Position, receivedAt time.Time, incremental bool) error {
	byID := make(map[int64]state.Location, len(devices))
	batch := make([]state.Location, 0, len(devices)+len(positions))

	for _, device := range devices {
		location := state.Location{
			ID: device.ID, Name: device.Name, Source: "traccar", Status: device.Status,
		}

		if device.Category != nil {
			location.Category = *device.Category
		}

		byID[device.ID] = location
		batch = append(batch, location)
	}

	for _, position := range positions {
		location, ok := byID[position.DeviceID]

		if !ok {
			if !incremental {
				continue
			}
			location, ok = store.Get(position.DeviceID)
			if !ok {
				location = state.Location{ID: position.DeviceID, Source: "traccar"}
			}
		}

		location.Position = &state.Position{
			Latitude: position.Latitude, Longitude: position.Longitude,
			Altitude: position.Altitude, Speed: position.Speed,
			Course: position.Course, Accuracy: position.Accuracy, Valid: position.Valid,
			Motion:        attribute[bool](position.Attributes, "motion"),
			Distance:      attribute[float64](position.Attributes, "distance"),
			TotalDistance: attribute[float64](position.Attributes, "totalDistance"),
			BatteryLevel:  attribute[float64](position.Attributes, "batteryLevel"),
			Charging:      attribute[bool](position.Attributes, "charge"),
			ObservedAt:    position.FixTime, ServerTime: position.ServerTime, ReceivedAt: receivedAt,
		}

		batch = append(batch, location)
	}

	err := store.Upsert(batch...)
	if err != nil {
		return fmt.Errorf("update locations: %w", err)
	}

	return nil
}

func attribute[T bool | float64](attributes map[string]any, name string) *T {
	value, ok := attributes[name].(T)
	if !ok {
		return nil
	}
	return &value
}

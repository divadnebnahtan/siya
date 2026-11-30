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

	err := run(stop, os.Stdout, os.Stderr, pollInterval)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(stop <-chan os.Signal, out, diagnostics io.Writer, interval time.Duration) error {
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
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-stop:
			return nil
		case <-timer.C:
		}

		err := refreshLocations(client, &store)
		select {
		case <-stop:
			return nil
		default:
		}

		if err != nil {
			fmt.Fprintf(diagnostics, "refresh locations: %v\n", err)
		} else {
			locations, _ := store.Snapshot()
			err := encoder.Encode(locations)
			if err != nil {
				return fmt.Errorf("write locations: %w", err)
			}
		}
		timer.Reset(interval)
	}
}

func refreshLocations(client *traccar.Client, store *state.Store) error {
	devices, err := client.GetDevices(traccar.GetDevicesRequest{})
	if err != nil {
		return err
	}

	positions, err := client.GetPositions(traccar.GetPositionsRequest{})
	if err != nil {
		return err
	}

	receivedAt := time.Now()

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
			continue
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

	err = store.Upsert(batch...)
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

package state

import (
	"errors"
	"fmt"
	"time"

	"github.com/divadnebnahtan/siya/backend/traccar"
)

// incremental applies valid positions and reports rejected positions.
// full validates entire batch before changing store
func (s *Store) ApplyTraccarUpdate(update traccar.LocationUpdate, incremental bool) error {
	if update.Err != nil {
		return update.Err
	}
	devices, positions := update.Devices, update.Positions
	// map (device ID, loc) so matching is O(1) instead of scanning every time
	deviceLocs := make(map[int64]Location, len(devices))
	// collect all locs to upsert at the same time
	batch := make([]Location, 0, len(devices)+len(positions))

	// create locations with all fields except Position (added next)
	for _, device := range devices {
		location := traccarDeviceLocation(device)
		deviceLocs[device.ID] = location
		batch = append(batch, location)
	}

	var rejected []error
	for _, position := range positions {
		location, ok := deviceLocs[position.DeviceID]

		if !ok {
			// ignore missing devices if it's not a full refresh (i.e. socket update)
			if !incremental {
				continue
			}
			// incremental: use previously known device info in store
			// create empty entry if that still doesn't exist (no history)
			location, ok = s.Get(position.DeviceID)
			if !ok {
				location = Location{ID: position.DeviceID, Source: "traccar"}
			}
		}

		// location.Position is *state.position
		// - can be edited via pointer
		// - can be nil
		location.Position = traccarPosition(position, update.ReceivedAt)
		if incremental {
			if location.ID <= 0 {
				rejected = append(rejected, fmt.Errorf("device ID must be positive: %d", location.ID))
				continue
			}
			err := location.Position.validate()
			if err != nil {
				rejected = append(rejected, fmt.Errorf("device %d: %w", location.ID, err))
				continue
			}
		}
		batch = append(batch, location)
	}

	err := s.Upsert(batch, incremental)
	if err != nil {
		return fmt.Errorf("update locations: %w", err)
	}

	return errors.Join(rejected...)
}

func traccarDeviceLocation(device traccar.Device) Location {
	location := Location{
		ID:     device.ID,
		Name:   device.Name,
		Source: "traccar",
		Status: device.Status,
	}

	if device.Category != nil {
		location.Category = *device.Category
	}

	return location
}

// converts Traccar API position to internal result.
// allows one of API handling and internal modelling to change without affecting the other
func traccarPosition(position traccar.Position, receivedAt time.Time) *Position {
	const kmphpkn = 1.852 // (km/h)/knot

	// attribute should only be used on pointer fields since it can be nil (unless handled)
	return &Position{
		Latitude:      position.Latitude,
		Longitude:     position.Longitude,
		Altitude:      position.Altitude,
		Speed:         position.Speed * kmphpkn,
		Course:        position.Course,
		Accuracy:      position.Accuracy,
		Valid:         position.Valid,
		Motion:        attribute[bool](position.Attributes, "motion"),
		Distance:      attribute[float64](position.Attributes, "distance"),
		TotalDistance: attribute[float64](position.Attributes, "totalDistance"),
		BatteryLevel:  attribute[float64](position.Attributes, "batteryLevel"),
		Charging:      attribute[bool](position.Attributes, "charge"),
		ObservedAt:    position.FixTime.UTC(),
		ServerTime:    position.ServerTime.UTC(),
		ReceivedAt:    receivedAt.UTC(),
	}
}

// casts any (in map) to either bool or float64 (specified) or nil on error
func attribute[T bool | float64](attributes map[string]any, name string) *T {
	value, ok := attributes[name].(T)
	if !ok {
		return nil
	}
	return &value
}

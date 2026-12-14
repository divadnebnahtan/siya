package state

import (
	"cmp"
	"fmt"
	"slices"
	"sync"
)

// keeps the latest location per device ID.
// lets readers wait for changes.
// DO NOT COPY after first use because sync state 'mu' and 'watchOnce'
type Store struct {
	mu        sync.RWMutex // can be held by arbitrary # of readers of one writer
	locations map[int64]Location
	watchOnce sync.Once // ensures changed is initialised once
	changed   chan struct{}
}

func (s *Store) Upsert(locations []Location, incremental bool) error {
	batch := make([]Location, 0, len(locations))
	for _, location := range locations {
		if location.ID <= 0 {
			return fmt.Errorf("device ID must be positive: %d", location.ID)
		}

		if location.Position != nil {
			err := location.Position.validate()
			if err != nil {
				return fmt.Errorf("device %d: %w", location.ID, err)
			}
		}

		// clone before saving so later changes cannot mutate stored data
		location = location.clone()
		p := location.Position
		// TODO: is this the best place for it?
		if p != nil {
			p.ObservedAt = p.ObservedAt.UTC()
			p.ServerTime = p.ServerTime.UTC()
			p.ReceivedAt = p.ReceivedAt.UTC()
		}

		batch = append(batch, location)
	}

	if len(batch) == 0 && incremental {
		return nil
	}

	s.initWatch()
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.locations == nil {
		s.locations = make(map[int64]Location, len(batch))
	}

	changed := false
	// removes 'stale' locations from internal state on non-incremental refresh
	// note stale here means a device that's removed not just offline or not-reporting
	// i.e. if a device is deleted or Traccar loses access to it
	if !incremental {
		present := make(map[int64]struct{}, len(batch))

		for _, location := range batch {
			present[location.ID] = struct{}{}
		}

		for id := range s.locations {
			if _, ok := present[id]; !ok {
				delete(s.locations, id)
				changed = true
			}
		}
	}

	for _, location := range batch {
		current := s.locations[location.ID]

		if !newerPosition(location.Position, current.Position) {
			location.Position = current.Position
		}

		if location != current {
			s.locations[location.ID] = location
			changed = true
		}
	}

	if changed {
		// closing channel wakes every current watcher
		// new channel tracks later changes.
		close(s.changed)
		s.changed = make(chan struct{})
	}

	return nil
}

// returns detached (cloned) locations, channel that closes on the next change.
func (s *Store) Snapshot() ([]Location, <-chan struct{}) {
	s.initWatch()
	s.mu.RLock() // readers don't have to wait for each other, only for writers

	locations := make([]Location, 0, len(s.locations))
	for _, location := range s.locations {
		locations = append(locations, location)
	}
	changed := s.changed
	s.mu.RUnlock()

	// stored values were cloned before insertion, so they are immutable after
	// hence deep copying can happen outside the lock
	for i, location := range locations {
		locations[i] = location.clone()
	}
	// sort by ID ascending
	slices.SortFunc(locations, func(a, b Location) int {
		return cmp.Compare(a.ID, b.ID)
	})

	return locations, changed
}

func (s *Store) initWatch() {
	s.watchOnce.Do(func() {
		s.changed = make(chan struct{})
	})
}

// detached copy of one location, or false if device unknown.
func (s *Store) Get(deviceID int64) (Location, bool) {
	s.mu.RLock()
	location, ok := s.locations[deviceID]
	s.mu.RUnlock()

	return location.clone(), ok
}

// current newer => FALSE, incoming newer => TRUE.
// first by ObservedAt, then ServerTime (double tie returns false)
func newerPosition(incoming, current *Position) bool {
	if incoming == nil {
		return false
	}
	if current == nil {
		return true
	}
	if incoming.ObservedAt.Equal(current.ObservedAt) {
		return incoming.ServerTime.After(current.ServerTime)
	}
	return incoming.ObservedAt.After(current.ObservedAt)
}

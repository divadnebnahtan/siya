package main

import (
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/divadnebnahtan/siya/backend/traccar"
)

const socketRetryInterval = 2 * time.Second

type locationUpdate struct {
	update     traccar.SocketUpdate
	receivedAt time.Time
	err        error
}

func streamLocations(client *traccar.Client, env config.Environment, done <-chan struct{}, messages chan<- locationUpdate) {
	for {
		err := client.StreamUpdates(env.TraccarEmail, env.TraccarPassword, done, func(update traccar.SocketUpdate, receivedAt time.Time) {
			select {
			case messages <- locationUpdate{update: update, receivedAt: receivedAt}:
			case <-done:
			}
		})

		select {
		case <-done:
			return
		case messages <- locationUpdate{err: err}:
		}

		timer := time.NewTimer(socketRetryInterval)

		select {
		case <-done:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

//go:build !windows

package main

import "errors"

func openObservationStream() (observationStream, error) {
	return observationStream{}, errors.New("live Packet Monitor is unavailable")
}

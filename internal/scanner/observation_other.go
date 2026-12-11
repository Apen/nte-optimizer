//go:build !windows

package scanner

import "errors"

func openObservationStream() (observationStream, error) {
	return observationStream{}, errors.New("live Packet Monitor is unavailable")
}

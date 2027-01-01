//go:build !linux && !windows

package itnetwork

import "errors"

// A search on this system is reported as failed, not as "nothing found".
func neighbors() ([]neighbor, error) {
	return nil, errors.New("this system has no readable neighbor table")
}

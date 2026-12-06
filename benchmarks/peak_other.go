//go:build !windows

package main

import "errors"

func peakWorkingSet() (uint64, error) {
	return 0, errors.New("medição de working set disponível no Windows")
}

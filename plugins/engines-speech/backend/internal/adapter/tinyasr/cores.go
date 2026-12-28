package tinyasr

import (
	"runtime"
	"slices"
)

// maxThreads is the number of threads past which the steps of the recognizer are too small to share.
const maxThreads = 4

// selectFastCores returns the numbers of the cores with at least nine tenths of the largest capacity.
func selectFastCores(capacities []int) []int {
	if len(capacities) == 0 {
		return nil
	}
	largest := slices.Max(capacities)
	var fast []int
	for core, capacity := range capacities {
		if capacity*10 >= largest*9 {
			fast = append(fast, core)
		}
	}
	return fast
}

func getThreadCount(fastCores, cores int) int {
	if fastCores > 0 {
		cores = fastCores
	}
	return min(cores, maxThreads)
}

func countThreads() uint32 {
	return uint32(getThreadCount(countFastCores(), runtime.NumCPU())) //nolint:gosec // at most maxThreads
}

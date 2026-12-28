package tinyasr

import (
	"runtime"
	"slices"
)

// maxThreads is the number of threads past which the steps of the recognizer are too small to share.
const maxThreads = 4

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
	var count uint32
	for range getThreadCount(countFastCores(), runtime.NumCPU()) {
		count++
	}
	return count
}

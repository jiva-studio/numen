package tinyasr

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func listFastCores() []int {
	var capacities []int
	for core := 0; ; core++ {
		raw, err := os.ReadFile(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpu_capacity", core))
		if err != nil {
			break
		}
		capacity, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			return nil
		}
		capacities = append(capacities, capacity)
	}
	return selectFastCores(capacities)
}

func bindToFastCores() (unbind func()) {
	var set, earlier unix.CPUSet
	for _, core := range listFastCores() {
		set.Set(core)
	}
	// A recognition on all cores is slower and correct, so a refusal is not an error.
	if set.Count() == 0 || unix.SchedGetaffinity(0, &earlier) != nil || unix.SchedSetaffinity(0, &set) != nil {
		return func() {}
	}
	return func() {
		// The thread runs on the cores it has where the system refuses.
		if err := unix.SchedSetaffinity(0, &earlier); err != nil {
			return
		}
	}
}

func countFastCores() int { return len(listFastCores()) }

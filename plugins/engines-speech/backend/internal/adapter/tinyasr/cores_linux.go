package tinyasr

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// listFastCores returns the cores whose capacity is close to that of the fastest one, none where the system does not
// tell the capacities.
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

// bindToFastCores binds the calling thread and returns what gives it its earlier cores back.
func bindToFastCores() (unbind func()) {
	var set, earlier unix.CPUSet
	for _, core := range listFastCores() {
		set.Set(core)
	}
	// A recognition on all cores is slower and correct, so a refusal is not an error.
	if set.Count() == 0 || unix.SchedGetaffinity(0, &earlier) != nil || unix.SchedSetaffinity(0, &set) != nil {
		return func() {}
	}
	return func() { _ = unix.SchedSetaffinity(0, &earlier) }
}

func countFastCores() int { return len(listFastCores()) }

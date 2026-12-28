package tinyasr

import (
	"slices"
	"testing"
)

func TestTheFastCoresAreThoseCloseToTheFastest(t *testing.T) {
	for _, one := range []struct{ capacities, want []int }{
		{[]int{325, 325, 325, 325, 1024, 1024}, []int{4, 5}},
		{[]int{250, 762, 762, 1024}, []int{3}},
		{[]int{1024, 1024}, []int{0, 1}},
		{nil, nil},
	} {
		if got := selectFastCores(one.capacities); !slices.Equal(got, one.want) {
			t.Errorf("of the capacities %v the fast cores are %v, want %v", one.capacities, got, one.want)
		}
	}
}

func TestTheThreadsAreAtMostFourAndOnTheFastCoresOnly(t *testing.T) {
	for _, one := range []struct{ fast, cores, want int }{{2, 8, 2}, {0, 8, 4}, {0, 2, 2}, {6, 8, 4}} {
		if got := getThreadCount(one.fast, one.cores); got != one.want {
			t.Errorf("with %d fast of %d cores there are %d threads, want %d", one.fast, one.cores, got, one.want)
		}
	}
}

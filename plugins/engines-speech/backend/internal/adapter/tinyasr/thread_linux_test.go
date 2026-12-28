package tinyasr

import (
	"runtime"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func areUsedAgain(ids []int) bool {
	const attempts, atOnce = 100, 64
	var used []int
	for range attempts {
		running, release := make(chan int, atOnce), make(chan struct{})
		for range atOnce {
			go func() {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				running <- unix.Gettid()
				<-release
			}()
		}
		for range atOnce {
			used = append(used, <-running)
		}
		close(release)
		if !slices.ContainsFunc(ids, func(id int) bool { return !slices.Contains(used, id) }) {
			return true
		}
	}
	return false
}

func TestTheThreadsOfRecognitionsStayAndGetTheirCoresBack(t *testing.T) {
	var before, after unix.CPUSet
	if err := unix.SchedGetaffinity(0, &before); err != nil {
		t.Fatal(err)
	}
	// Go never ends the main thread of a program, and only one of the recognitions can run on it.
	recognitions := []*thread{startThread(), startThread(), startThread()}
	ids := make([]int, len(recognitions))
	for i, one := range recognitions {
		one.run(func() { ids[i] = unix.Gettid() })
	}
	for _, one := range recognitions {
		one.stop()
	}

	if !areUsedAgain(ids) {
		t.Fatalf("no later work ran on all of the threads %v", ids)
	}
	for _, id := range ids {
		if err := unix.SchedGetaffinity(id, &after); err != nil {
			t.Errorf("a thread ended with its recognition: %v", err)
		} else if after != before {
			t.Errorf("a thread keeps the cores %v, it had %v", after, before)
		}
	}
}

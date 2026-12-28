package tinyasr

import (
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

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

	// A thread that ends does so within a moment of the stop.
	time.Sleep(200 * time.Millisecond)

	for _, id := range ids {
		if err := unix.SchedGetaffinity(id, &after); err != nil {
			t.Errorf("a thread ended with its recognition: %v", err)
		} else if after != before {
			t.Errorf("a thread keeps the cores %v, it had %v", after, before)
		}
	}
}

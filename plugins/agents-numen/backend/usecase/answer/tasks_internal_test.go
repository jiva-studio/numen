package answer

import (
	"context"
	"testing"
)

func TestRunningCancelsRemainingTasksOnClose(t *testing.T) {
	r := &runningTasks{vaults: map[*context.CancelFunc]string{}}

	var firstCanceled, secondCanceled, thirdCanceled bool
	var first context.CancelFunc = func() { firstCanceled = true }
	var second context.CancelFunc = func() { secondCanceled = true }
	var third context.CancelFunc = func() { thirdCanceled = true }

	if !r.add(&first, "") || !r.add(&second, "") || !r.add(&third, "") {
		t.Fatal("add rejected a task before close")
	}
	r.remove(&second)
	if len(r.vaults) != 2 {
		t.Fatalf("len(vaults) = %d, want 2", len(r.vaults))
	}

	r.close()

	if !firstCanceled || secondCanceled || !thirdCanceled {
		t.Errorf("canceled = (%v, %v, %v), want (true, false, true)", firstCanceled, secondCanceled, thirdCanceled)
	}
	if len(r.vaults) != 0 {
		t.Errorf("len(vaults) after close = %d, want 0", len(r.vaults))
	}
}

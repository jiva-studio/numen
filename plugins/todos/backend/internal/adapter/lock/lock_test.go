package lock

import (
	"sync"
	"testing"
)

func TestNewSerializesConcurrentAccess(t *testing.T) {
	l := New()
	var count int
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 100 {
				l.Lock()
				count++
				l.Unlock()
			}
		})
	}
	wg.Wait()
	if count != 200 {
		t.Fatalf("count = %d, want 200", count)
	}
}

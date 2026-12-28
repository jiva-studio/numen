package plugin

import (
	"testing"
	"testing/synctest"
)

func TestAPluginStartsWhileAScanWaitsForAnEarlierStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := NewScanGate()
		scanned := make(chan struct{})
		gate.holdStart()
		go func() {
			gate.holdScan()
			close(scanned)
		}()
		synctest.Wait()

		gate.holdStart()
		gate.releaseStart()
		synctest.Wait()
		select {
		case <-scanned:
			t.Fatal("the scan ran while the earlier start was under way")
		default:
		}

		gate.releaseStart()
		<-scanned
	})
}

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

func TestConcurrentScansAreSerialized(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := NewScanGate()
		gate.holdScan()
		entered := make(chan struct{})
		go func() {
			gate.holdScan()
			gate.releaseScan()
			close(entered)
		}()
		synctest.Wait()
		select {
		case <-entered:
			t.Error("the second scan overlapped the first")
		default:
		}
		gate.releaseScan()
		<-entered
	})
}

func TestHostShutdownSignalsTheOriginalChannel(t *testing.T) {
	mode := NewMode()
	closed := mode.GetClosedChan()
	if closed == nil || mode.IsClosed() {
		t.Fatal("the host must start with an open shutdown channel")
	}
	mode.close()
	select {
	case <-closed:
	default:
		t.Error("the shutdown channel was not closed")
	}
}

func TestBindingChangesTheActiveVaultPath(t *testing.T) {
	mode := NewMode()
	path := t.TempDir()
	NewBinding(nil, mode).SetVaultPath(path)
	if got := mode.GetVaultPath(); got != path {
		t.Errorf("active vault = %q, want %q", got, path)
	}
}

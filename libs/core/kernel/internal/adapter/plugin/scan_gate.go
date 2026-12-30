package plugin

import "sync"

// ScanGate keeps a scan of the plugin folders and the start of a plugin apart, so that a plugin is not
// started while the set of plugins changes. One scan or any number of starts hold it. A scan that waits does not
// hold back a new start: a plugin may need another one started before its own start can end, and the scan waits for
// both. What needs a plugin to stay stopped holds the gate as a scan does.
type ScanGate struct {
	mu         sync.Mutex
	released   *sync.Cond
	starts     int
	isScanning bool
}

// NewScanGate creates a gate that no scan and no start holds.
func NewScanGate() *ScanGate {
	gate := &ScanGate{}
	gate.released = sync.NewCond(&gate.mu)
	return gate
}

func (g *ScanGate) holdScan() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for g.isScanning || g.starts > 0 {
		g.released.Wait()
	}
	g.isScanning = true
}

func (g *ScanGate) releaseScan() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.isScanning = false
	g.released.Broadcast()
}

func (g *ScanGate) holdStart() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for g.isScanning {
		g.released.Wait()
	}
	g.starts++
}

func (g *ScanGate) releaseStart() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.starts--
	g.released.Broadcast()
}

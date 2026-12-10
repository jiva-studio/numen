package loops

import (
	"context"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Wakes keeps what the sync loop has to pass over until the loop takes it: a vault named twice before is kept once,
// with the highest seq the server named for it, so no wake is lost and none is repeated.
type Wakes struct {
	mu       sync.Mutex
	clock    ports.Clock
	pending  ports.PendingWakes
	settles  map[domain.VaultID]settle
	passes   map[domain.VaultID]settle
	isAllNow bool
	signal   chan struct{}
}

// settle is the one wake of a vault at a time: when its changed files are old enough to send, or when a file it held is
// tried again.
type settle struct {
	at     time.Time
	cancel context.CancelFunc
}

// NewWakes returns wakes whose wakes at a time wait on clock.
func NewWakes(clock ports.Clock) *Wakes {
	return &Wakes{mu: sync.Mutex{}, clock: clock, pending: newPendingWakes(), settles: map[domain.VaultID]settle{},
		passes: map[domain.VaultID]settle{}, isAllNow: false, signal: make(chan struct{}, 1)}
}

func newPendingWakes() ports.PendingWakes {
	return ports.PendingWakes{Changed: nil, Hinted: map[domain.VaultID]uint64{}, IsAll: false}
}

var (
	_ ports.Waker       = (*Wakes)(nil)
	_ ports.SettleWaker = (*Wakes)(nil)
)

// Wake names a vault whose files changed.
func (w *Wakes) Wake(vault domain.VaultID) {
	w.mu.Lock()
	if !slices.Contains(w.pending.Changed, vault) {
		w.pending.Changed = append(w.pending.Changed, vault)
	}
	w.mu.Unlock()
	w.notify()
}

// WakeForSeq names a vault the server holds the change seq of.
func (w *Wakes) WakeForSeq(vault domain.VaultID, seq uint64) {
	w.mu.Lock()
	w.pending.Hinted[vault] = max(w.pending.Hinted[vault], seq)
	w.mu.Unlock()
	w.notify()
}

// PassVault names a vault to pass over whatever seq it has, as a vault that was just connected.
func (w *Wakes) PassVault(vault domain.VaultID) { w.WakeForSeq(vault, math.MaxUint64) }

// WakeAll asks for a pass over every vault; while the loop backs off it is left for a later take.
func (w *Wakes) WakeAll() {
	w.mu.Lock()
	w.pending.IsAll = true
	w.mu.Unlock()
	w.notify()
}

// WakeAllNow asks for a pass over every vault at the next take, even while the loop backs off.
func (w *Wakes) WakeAllNow() {
	w.mu.Lock()
	w.pending.IsAll, w.isAllNow = true, true
	w.mu.Unlock()
	w.notify()
}

// WakeAt names the vault as changed at the time, unless a wake of it comes no later.
func (w *Wakes) WakeAt(vault domain.VaultID, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wakeAt(w.settles, vault, at, w.Wake)
}

// PassVaultAt names the vault to pass over whatever seq it has at the time, unless such a wake of it comes no later.
func (w *Wakes) PassVaultAt(vault domain.VaultID, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wakeAt(w.passes, vault, at, w.PassVault)
}

func (w *Wakes) wakeAt(timers map[domain.VaultID]settle, vault domain.VaultID, at time.Time, wake func(domain.VaultID)) {
	if kept, isKept := timers[vault]; isKept && !kept.at.After(at) {
		return
	}
	if kept, isKept := timers[vault]; isKept {
		kept.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	timers[vault] = settle{at: at, cancel: cancel}
	go w.wakeLater(ctx, timers, vault, at, wake)
}

func (w *Wakes) wakeLater(ctx context.Context, timers map[domain.VaultID]settle, vault domain.VaultID, at time.Time, wake func(domain.VaultID)) {
	if w.clock.Wait(ctx, at.Sub(w.clock.Now())) != nil {
		return
	}
	w.mu.Lock()
	if kept, isKept := timers[vault]; isKept && kept.at.Equal(at) {
		delete(timers, vault)
	}
	w.mu.Unlock()
	wake(vault)
}

// WatchWakes returns a channel that receives once something is named after the last take.
func (w *Wakes) WatchWakes() <-chan struct{} { return w.signal }

// TakeWakes returns what was named and forgets it. Hints, and a pass over every vault not asked for now, are left for a
// later take unless isHintTaken.
func (w *Wakes) TakeWakes(isHintTaken bool) ports.PendingWakes {
	w.mu.Lock()
	defer w.mu.Unlock()
	taken := w.pending
	w.pending = newPendingWakes()
	if !isHintTaken {
		taken.Hinted, w.pending.Hinted = map[domain.VaultID]uint64{}, maps.Clone(taken.Hinted)
		if !w.isAllNow {
			taken.IsAll, w.pending.IsAll = false, taken.IsAll
		}
	}
	if taken.IsAll {
		w.isAllNow = false
	}
	return taken
}

func (w *Wakes) notify() {
	select {
	case w.signal <- struct{}{}:
	default:
	}
}

// ChainWake carries the hint of a longer chain to the loop of the chain: hints sent before the loop takes one are kept as one.
type ChainWake struct{ signal chan struct{} }

// NewChainWake returns a wake that holds one hint.
func NewChainWake() *ChainWake { return &ChainWake{signal: make(chan struct{}, 1)} }

// WakeChain asks the loop of the chain to read the chain of the server.
func (w *ChainWake) WakeChain() {
	select {
	case w.signal <- struct{}{}:
	default:
	}
}

// WatchChain returns the channel the loop of the chain waits on.
func (w *ChainWake) WatchChain() <-chan struct{} { return w.signal }

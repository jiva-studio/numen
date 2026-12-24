package syncvaulttest

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// LoopPass records the passes and runs Run for each.
type LoopPass struct {
	mu    sync.Mutex
	Calls []domain.VaultID
	Pulls []domain.VaultID
	Run   func(ctx context.Context, id domain.VaultID) error
}

func (f *LoopPass) Execute(ctx context.Context, id domain.VaultID) error {
	f.mu.Lock()
	f.Calls = append(f.Calls, id)
	run := f.Run
	f.mu.Unlock()
	if run != nil {
		return run(ctx, id)
	}
	return nil
}

// Pull records the vault as passed over without sending, then runs it as Execute does.
func (f *LoopPass) Pull(ctx context.Context, id domain.VaultID) error {
	f.mu.Lock()
	f.Pulls = append(f.Pulls, id)
	f.mu.Unlock()
	return f.Execute(ctx, id)
}

// GetCalls returns a snapshot of the recorded pass vault IDs.
func (f *LoopPass) GetCalls() []domain.VaultID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.VaultID(nil), f.Calls...)
}

// LoopHost lists Vaults and counts the listings.
type LoopHost struct {
	mu     sync.Mutex
	Vaults []domain.Vault
	Err    error
	Calls  int
}

func (f *LoopHost) GetVaults(_ context.Context) ([]domain.Vault, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls++
	if f.Err != nil {
		return nil, f.Err
	}
	return append([]domain.Vault(nil), f.Vaults...), nil
}

func (f *LoopHost) GetFiles(domain.VaultID) ports.Files         { return nil }
func (f *LoopHost) GetAbsent(domain.VaultID) ports.Absent       { return nil }
func (f *LoopHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (f *LoopHost) Store(domain.VaultID) ports.Store            { return nil }

// Links keeps the links of the vaults in memory.
type Links struct {
	mu    sync.Mutex
	Links map[domain.VaultID]vaultlink.Link
	Errs  map[domain.VaultID]error
}

// NewLinks returns Links with no vault.
func NewLinks() *Links {
	return &Links{
		mu:    sync.Mutex{},
		Links: map[domain.VaultID]vaultlink.Link{},
		Errs:  map[domain.VaultID]error{},
	}
}

func (f *Links) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, isSet := f.Errs[id]; isSet {
		return vaultlink.Link{}, err
	}
	link, isFound := f.Links[id]
	if !isFound {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *Links) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Links[id] = link
	return nil
}

func (f *Links) UpdateLink(_ context.Context, _ domain.VaultID, _ func(*vaultlink.Link) error) error {
	return nil
}

// LoopHealth records every reported and cleared warning.
type LoopHealth struct {
	mu        sync.Mutex
	Reported  []health.Item
	Cleared   []string
	ReportErr error
	ClearErrs map[string]error
	raised    map[string]bool
}

// NewLoopHealth returns a LoopHealth whose clears succeed.
func NewLoopHealth() *LoopHealth {
	return &LoopHealth{mu: sync.Mutex{}, Reported: nil, Cleared: nil, ReportErr: nil, ClearErrs: map[string]error{}, raised: map[string]bool{}}
}

func (f *LoopHealth) Report(_ context.Context, item health.Item) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Reported = append(f.Reported, item)
	f.raised[item.Key] = true
	return f.ReportErr
}

// IsRaised reports whether the last call about the key raised it.
func (f *LoopHealth) IsRaised(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.raised[key]
}

func (f *LoopHealth) Clear(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Cleared = append(f.Cleared, key)
	f.raised[key] = false
	return f.ClearErrs[key]
}

// LoopClock is a clock at Time that records the waits and runs WaitFn for each.
type LoopClock struct {
	mu     sync.Mutex
	Time   time.Time
	Waits  []time.Duration
	WaitFn func(ctx context.Context, d time.Duration) error
}

func (f *LoopClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Time
}

// Advance moves the clock on by d.
func (f *LoopClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Time = f.Time.Add(d)
}

func (f *LoopClock) Wait(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.Waits = append(f.Waits, d)
	fn := f.WaitFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, d)
	}
	<-ctx.Done()
	return ctx.Err()
}

// Jitter records its limits and picks with PickFn, or zero.
type Jitter struct {
	mu     sync.Mutex
	Limits []time.Duration
	PickFn func(limit time.Duration) time.Duration
}

func (f *Jitter) Pick(limit time.Duration) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Limits = append(f.Limits, limit)
	if f.PickFn != nil {
		return f.PickFn(limit)
	}
	return 0
}

// Warner counts its calls and returns Err.
type Warner struct {
	mu    sync.Mutex
	Calls int
	Err   error
}

func (f *Warner) Execute(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls++
	return f.Err
}

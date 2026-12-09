package synctest

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

// NewPhone makes a computer that is a phone: it restores the identity of the words, joins the account, signs in
// and lists the files that are downloaded on tap instead of downloading them.
func NewPhone(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	phone := NewSecondComputer(t, server, clock, vault, words)
	phone.LazyHeavy = true
	return phone
}

func (c *Computer) FetchDeps() groups.Fetch {
	return groups.Fetch{
		Stage: c.getDownloadFile(), Revisions: cloud.NewRevisions(c.Cloud), Format: cloud.RevisionFormat{},
		Openers: ports.Openers{Blobs: blobseal.Cipher{}, Metas: syncformat.New()}, Blobs: cloud.NewBlobs(c.Cloud.BlobAPI), Crypto: c.Account, Host: c.Host, State: c.State,
		Shares: c.ShareDeps().Reader, Identity: c.Account, Chain: c.Cloud,
	}
}

func (c *Computer) DropDeps() dropdownload.Deps {
	return dropdownload.Deps{Host: c.Host, State: c.State}
}

// HintStream is the stream of hints of the server: Watch returns when its context ends, and calls changed with the vault
// each hint names.
type HintStream interface {
	Watch(ctx context.Context, changed func(domain.VaultID)) error
}

// GetLifecycleDeps are the dependencies of the lifecycle: the loop over the vaults at the interval, and the stream
// the test gives, whose hints pass over the vault they name.
func (c *Computer) GetLifecycleDeps(interval time.Duration, stream HintStream, changed <-chan domain.VaultID) lifecycle.Deps {
	pass := c.NewSyncVault()
	return lifecycle.Deps{
		Loops: map[string]lifecycle.Loop{
			"sync": syncRunner{c: c, interval: interval, changed: changed}, "hints": hintRunner{stream: stream, pass: pass},
		},
		FinalPass: c.NewFinalPass(pass), IsUnreachable: cloud.IsUnreachable, Report: nil,
	}
}

// NewFinalPass returns the final pass of the lifecycle over pass.
func (c *Computer) NewFinalPass(pass finalpass.Pass) *finalpass.FinalPass {
	return finalpass.NewFinalPass(finalpass.Deps{Pass: pass, Host: c.Host, State: c.State, Clock: c.Clock, IsUnreachable: cloud.IsUnreachable})
}

type syncRunner struct {
	c        *Computer
	interval time.Duration
	changed  <-chan domain.VaultID
}

func (r syncRunner) Execute(ctx context.Context) error {
	return syncvault.NewRunSync(r.c.RunDeps(r.interval, r.changed)).Execute(ctx)
}

type hintRunner struct {
	stream HintStream
	pass   finalpass.Pass
}

func (r hintRunner) Execute(ctx context.Context) error {
	var mu sync.Mutex
	var failed []error
	err := r.stream.Watch(ctx, func(id domain.VaultID) {
		if err := r.pass.Execute(ctx, id); err != nil {
			mu.Lock()
			failed = append(failed, err)
			mu.Unlock()
		}
	})
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(append(failed, err)...)
}

func (c *Computer) WriteFileOfSize(id domain.VaultID, path string, size int) string {
	content := strings.Repeat("g", size)
	c.Vaults.With(id).WriteFile(path, content)
	return content
}

func (c *Computer) ListAbsent(t *testing.T, id domain.VaultID) []host.AbsentFile {
	t.Helper()
	files, err := c.Vaults.With(id).ListAbsentFiles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (c *Computer) IsAbsent(t *testing.T, id domain.VaultID, path string) bool {
	t.Helper()
	for _, one := range c.ListAbsent(t, id) {
		if one.Path == path {
			return true
		}
	}
	return false
}

const (
	// ComputerVault and PhoneVault are the names of the two vaults of a PhoneWorld.
	ComputerVault = "Test"
	PhoneVault    = "Phone"
)

// PhoneWorld is one account on a server with a computer and a phone, the phone connected to the synced vault of
// the computer, as the background of the phone features has it.
type PhoneWorld struct {
	Server   *Server
	Clock    *Clock
	Computer *Computer
	Phone    *Computer
	fetch    *fetchfile.FetchFile
}

func NewPhoneWorld(t *testing.T) *PhoneWorld {
	t.Helper()
	clock := NewClock(GetStart())
	server := NewServer(t, clock)
	words := NewWords(t)
	computer := NewFirstComputer(t, server, clock, ComputerVault, words)
	computer.Connect(t, ComputerVault)
	phone := NewPhone(t, server, clock, PhoneVault, words)
	phone.ConnectExisting(t, PhoneVault, computer.Link(t, ComputerVault).RemoteVaultID)
	return &PhoneWorld{
		Server: server, Clock: clock, Computer: computer, Phone: phone, fetch: phone.FetchDeps().NewFetchFile(),
	}
}

func (w *PhoneWorld) SyncComputer(t *testing.T) {
	t.Helper()
	if err := w.Computer.Sync(t.Context(), ComputerVault); err != nil {
		t.Fatal(err)
	}
}

func (w *PhoneWorld) SyncPhone(t *testing.T) {
	t.Helper()
	if err := w.Phone.Sync(t.Context(), PhoneVault); err != nil {
		t.Fatal(err)
	}
}

func (w *PhoneWorld) Fetch(ctx context.Context, path string) error {
	return w.fetch.Execute(ctx, PhoneVault, path)
}

func (w *PhoneWorld) DropDownload(ctx context.Context, path string) error {
	return dropdownload.NewDropDownload(w.Phone.DropDeps()).Execute(ctx, PhoneVault, path)
}

func (w *PhoneWorld) WriteGuide(t *testing.T, path string) string {
	t.Helper()
	content := w.Computer.WriteFileOfSize(ComputerVault, path, 5<<20)
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)
	w.SyncPhone(t)
	return content
}

// Stream is the stream of hints of the server, the network edge of a phone: it counts the streams that are open
// and lets a test send a hint down them.
type Stream struct {
	open   atomic.Int32
	opened atomic.Int32
	mu     sync.Mutex
	hints  []func(domain.VaultID)
}

func (s *Stream) Watch(ctx context.Context, changed func(domain.VaultID)) error {
	s.open.Add(1)
	s.opened.Add(1)
	defer s.open.Add(-1)
	s.mu.Lock()
	s.hints = append(s.hints, changed)
	s.mu.Unlock()
	<-ctx.Done()
	return ctx.Err()
}

func (s *Stream) CountOpen() int { return int(s.open.Load()) }

func (s *Stream) CountOpened() int { return int(s.opened.Load()) }

func (s *Stream) SendHint(id domain.VaultID) {
	s.mu.Lock()
	calls := append([]func(domain.VaultID){}, s.hints...)
	s.mu.Unlock()
	for _, call := range calls {
		call(id)
	}
}

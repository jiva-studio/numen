package textversion_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// plugins is the plugins installed, each switched on or off.
type plugins struct {
	mu       sync.Mutex
	all      []string
	disabled map[string]bool
}

func (p *plugins) IsEnabled(pluginID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.all, pluginID) && !p.disabled[pluginID]
}

func (p *plugins) setEnabled(id string, isEnabled bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.disabled == nil {
		p.disabled = map[string]bool{}
	}
	p.disabled[id] = !isEnabled
}

// listener is every change of versions reported.
type listener struct {
	mu      sync.Mutex
	changes []string
}

func (l *listener) ReportVersionsChanged(_ domain.Vault, path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.changes = append(l.changes, path)
}

func (l *listener) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.changes
	l.changes = nil
	return out
}

// fakeProvider, on create, makes a text with make and puts it through the use case, the way a plugin calls the host.
type fakeProvider struct {
	pluginID string
	kind     domain.TextKind
	versions *textversiontest.TextVersions
	vault    domain.Vault
	make     func(path string, source domain.VersionText, hasSource bool) []domain.TextSegment
	files    map[string][]byte

	mu      sync.Mutex
	created int
}

func (f *fakeProvider) create(ctx context.Context, path string, source domain.TextVersionID) error {
	params := plugin.TextPut{Path: path, Source: source, Kind: f.kind}
	var segments []domain.TextSegment
	if source == "" {
		params.InputHash = domain.HashContent(f.files[path])
		params.Key = "file-" + params.InputHash[:8]
		segments = f.make(path, domain.VersionText{}, false)
	} else {
		text, err := f.versions.Texts.GetVersionText(ctx, f.vault, path, source)
		if err != nil {
			return err
		}
		params.InputHash = text.Version().TextHash
		params.Key = "from-" + strings.ReplaceAll(string(source), "/", "-")
		segments = f.make(path, text, true)
	}
	params.Segments = segments
	f.mu.Lock()
	f.created++
	f.mu.Unlock()
	_, err := f.versions.PutVersion(ctx, f.vault, f.pluginID, params)
	return err
}

func (f *fakeProvider) getCreatedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created
}

func steppingClock() *minuteClock {
	return &minuteClock{now: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)}
}

type minuteClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *minuteClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Minute)
	return c.now
}

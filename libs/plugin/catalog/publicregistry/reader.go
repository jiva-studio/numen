// Package publicregistry reads what the public plugin registry publishes about plugins: the audit and
// the provenance of the version it lists of each plugin, the audits of each plugin it keeps, the
// revoked plugin versions, and the report of each plugin: its releases, checks, quality, dependencies,
// downloads and release files.
//
// The registry is the JSON document URL. The last copy read is kept in a file, so that an
// application that starts offline still knows the revoked versions.
package publicregistry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// URL is the address the registry is published at.
const URL = "https://dl.numen.md/plugins/registry/latest.json"

// Schema is the version of the shape of the registry document this reader reads.
const Schema = 1

const maxDocumentBytes = 16 << 20

// ErrStatus is an answer of the registry that is not 200.
var ErrStatus = errors.New("the registry did not answer 200")

// ErrMalformed is a registry document this reader cannot read.
var ErrMalformed = errors.New("the registry document is malformed")

// Clock tells the time the age of a copy is taken from.
type Clock interface {
	Now() time.Time
}

// Config is where the registry is read from and kept. A copy younger than TTL is not read again,
// a failed read is not repeated within RetryAfter, and Client sends the requests and bounds their time. Clock is
// the clock the age is taken from. OnRevocationsChange, when set, is called after a read that
// changed the revoked versions. OnFailure, when set, is given the error of each request of the
// registry that failed and of each copy that could not be written.
type Config struct {
	URL                 string
	CachePath           string
	TTL                 time.Duration
	RetryAfter          time.Duration
	Client              *http.Client
	Clock               Clock
	OnRevocationsChange func()
	OnFailure           func(error)
}

// Reader reads the registry and keeps the last copy it read in memory and in the cache file.
type Reader struct {
	config Config
	load   sync.Once
	fetch  sync.Mutex

	mu        sync.RWMutex
	read      document
	state     catalog.SecurityState
	readAt    time.Time
	attemptAt time.Time
	isFailed  bool
}

// New returns the reader of the config. Nothing is read before the first call.
func New(config Config) *Reader {
	return &Reader{config: config}
}

// ReadSecurity returns the copy of the registry while it is younger than the TTL, else the
// registry read anew. When the registry cannot be read, the failure goes to OnFailure and the
// last copy is returned; with none, an empty state.
func (r *Reader) ReadSecurity(ctx context.Context) catalog.SecurityState {
	r.loadCache()
	if state, isDue := r.getCopy(); !isDue {
		return state
	}
	r.fetch.Lock()
	defer r.fetch.Unlock()
	if state, isDue := r.getCopy(); !isDue {
		return state
	}
	read, state, err := r.requestDocument(ctx)
	if err != nil {
		return r.recordFailure(err)
	}
	isChanged := r.replace(read, state)
	r.report(r.writeCache())
	if isChanged && r.config.OnRevocationsChange != nil {
		r.config.OnRevocationsChange()
	}
	return state
}

// FindRevocation returns the reason the registry gives for revoking the plugin at the version, from
// the last copy read, and whether it revokes it.
func (r *Reader) FindRevocation(pluginID, version string) (string, bool) {
	r.loadCache()
	r.mu.RLock()
	defer r.mu.RUnlock()
	revocation, ok := r.state.FindRevocation(pluginID, version)
	return revocation.Reason, ok
}

func (r *Reader) getCopy() (catalog.SecurityState, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := r.config.Clock.Now()
	hasCopy := !r.readAt.IsZero()
	if hasCopy && now.Sub(r.readAt) < r.config.TTL {
		return r.state, false
	}
	if r.isFailed && now.Sub(r.attemptAt) < r.config.RetryAfter {
		return r.state, false
	}
	return r.state, true
}

func (r *Reader) recordFailure(err error) catalog.SecurityState {
	r.mu.Lock()
	r.attemptAt = r.config.Clock.Now()
	r.isFailed = true
	current := r.state
	r.mu.Unlock()
	r.report(err)
	return current
}

func (r *Reader) report(err error) {
	if err != nil && r.config.OnFailure != nil {
		r.config.OnFailure(err)
	}
}

func (r *Reader) replace(read document, state catalog.SecurityState) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	isChanged := !slices.Equal(r.state.Revocations, state.Revocations)
	r.read = read
	r.state = state
	r.readAt = r.config.Clock.Now()
	r.attemptAt = r.readAt
	r.isFailed = false
	return isChanged
}

func (r *Reader) requestDocument(ctx context.Context) (read document, state catalog.SecurityState, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.config.URL, nil)
	if err != nil {
		return document{}, catalog.SecurityState{}, fmt.Errorf("create the registry request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.config.Client.Do(req)
	if err != nil {
		return document{}, catalog.SecurityState{}, fmt.Errorf("request the registry: %w", err)
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return document{}, catalog.SecurityState{}, fmt.Errorf("%w: %d", ErrStatus, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentBytes))
	if err != nil {
		return document{}, catalog.SecurityState{}, fmt.Errorf("read the registry: %w", err)
	}
	return decodeDocument(body)
}

func (r *Reader) loadCache() {
	r.load.Do(func() {
		data, err := os.ReadFile(r.config.CachePath)
		if err != nil {
			return
		}
		var stored cacheFile
		if json.Unmarshal(data, &stored) != nil {
			return
		}
		state, err := stored.Document.toState()
		if err != nil {
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.read = stored.Document
		r.state = state
		r.readAt = stored.ReadAt
	})
}

func (r *Reader) writeCache() error {
	r.mu.RLock()
	stored := cacheFile{ReadAt: r.readAt, Document: r.read}
	r.mu.RUnlock()
	data, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("encode the registry copy: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.config.CachePath), 0o700); err != nil {
		return fmt.Errorf("create the registry copy folder: %w", err)
	}
	if err := atomicfile.WriteFile(r.config.CachePath, bytes.NewReader(data), 0o600); err != nil {
		return fmt.Errorf("write the registry copy: %w", err)
	}
	return nil
}

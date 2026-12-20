// Package datafile keeps, in the data folder the host grants the plugin, when this device first saw each device entry of
// the chain of the account, and the deletions of an account that were sent and not answered yet at each server address.
// Where the host grants no folder, they last as long as the plugin runs.
package datafile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

const (
	fileName = "account.json"
	fileMode = 0o600
	dirMode  = 0o700
)

type document struct {
	Seen      map[string]int64    `json:"seen,omitempty"`
	Deletions map[string][]string `json:"deletions,omitempty"`
}

// File is the data file of the plugin. It reads the data folder at each call, so the folder the host grants is the one in
// force.
type File struct {
	mu     sync.Mutex
	memory document
}

// New returns the data file.
func New() *File {
	return &File{mu: sync.Mutex{}, memory: document{Seen: nil, Deletions: map[string][]string{}}}
}

// ReadEntrySightings returns when this device first saw each entry of the chain, nil when nothing was written yet.
func (f *File) ReadEntrySightings(_ context.Context) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored, err := f.read()
	return stored.Seen, err
}

// WriteEntrySightings writes seen over the stored map, so a vault missing from seen is forgotten.
func (f *File) WriteEntrySightings(_ context.Context, seen map[string]int64) error {
	return f.change(func(stored *document) bool {
		stored.Seen = seen
		return true
	})
}

// GetDeletions returns the deletions of the account server at the address.
func (f *File) GetDeletions(address string) *Deletions {
	normalized, err := accountprotocol.NormalizeAddress(address)
	if err != nil {
		normalized = address
	}
	return &Deletions{file: f, server: normalized}
}

// Deletions are the deletions of accounts sent to one server and not answered yet.
type Deletions struct {
	file   *File
	server string
}

// MarkDeletion records that the device sent the deletion of the account.
func (d *Deletions) MarkDeletion(_ context.Context, account string) error {
	return d.file.change(func(stored *document) bool {
		if slices.Contains(stored.Deletions[d.server], account) {
			return false
		}
		stored.Deletions[d.server] = append(stored.Deletions[d.server], account)
		return true
	})
}

// IsDeletionPending reports whether a deletion of the account waits to be finished.
func (d *Deletions) IsDeletionPending(_ context.Context, account string) (bool, error) {
	d.file.mu.Lock()
	defer d.file.mu.Unlock()
	stored, err := d.file.read()
	return slices.Contains(stored.Deletions[d.server], account), err
}

// ClearDeletion is a no-op for an account with no deletion on record at this server.
func (d *Deletions) ClearDeletion(_ context.Context, account string) error {
	return d.file.change(func(stored *document) bool {
		accounts := stored.Deletions[d.server]
		if !slices.Contains(accounts, account) {
			return false
		}
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="an empty list of a server and no list both read as no deletion"
		if left := slices.DeleteFunc(slices.Clone(accounts), func(one string) bool { return one == account }); len(left) > 0 {
			stored.Deletions[d.server] = left
		} else {
			delete(stored.Deletions, d.server)
		}
		return true
	})
}

func (f *File) change(apply func(stored *document) bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored, err := f.read()
	if err != nil {
		return err
	}
	if !apply(&stored) {
		return nil
	}
	return f.write(stored)
}

func (f *File) read() (document, error) {
	path, isGranted := getPath()
	if !isGranted {
		return cloneDocument(f.memory), nil
	}
	stored := document{Seen: nil, Deletions: map[string][]string{}}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stored, nil
	}
	if err != nil {
		return stored, fmt.Errorf("read the data of Numen Account: %w", err)
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		return document{Seen: nil, Deletions: map[string][]string{}}, fmt.Errorf("read the data of Numen Account: %w", err)
	}
	if stored.Deletions == nil {
		stored.Deletions = map[string][]string{}
	}
	return stored, nil
}

func (f *File) write(stored document) error {
	path, isGranted := getPath()
	if !isGranted {
		f.memory = cloneDocument(stored)
		return nil
	}
	content, err := json.Marshal(stored)
	// gomutants:disable-next-line BRANCH_IF reason="a document of maps of strings, numbers and lists of strings always marshals"
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("write the data of Numen Account: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, fileMode); err != nil {
		return fmt.Errorf("write the data of Numen Account: %w", err)
	}
	// gomutants:disable-next-line BRANCH_IF reason="the rename fails only onto a folder, which read refuses before any write"
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("write the data of Numen Account: %w", err)
	}
	return nil
}

func getPath() (string, bool) {
	dir, err := cache.GetDataDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, fileName), true
}

func cloneDocument(stored document) document {
	deletions := make(map[string][]string, len(stored.Deletions))
	for server, accounts := range stored.Deletions {
		deletions[server] = slices.Clone(accounts)
	}
	return document{Seen: maps.Clone(stored.Seen), Deletions: deletions}
}

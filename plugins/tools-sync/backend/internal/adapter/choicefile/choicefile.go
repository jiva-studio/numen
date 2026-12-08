// Package choicefile keeps, in the data folder the host grants the plugin, the identities that chose Numen Sync on this
// device at each sync server address.
package choicefile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

const (
	fileName = "choices.json"
	fileMode = 0o600
	dirMode  = 0o700
)

// document is the stored form: the account fingerprints that chose Numen Sync, per normalized server address.
type document struct {
	Servers map[string][]string `json:"servers"`
}

// File is the file of the choices. It reads the data folder at each call, so the folder the host grants is the one in
// force; where the host grants none, the choices last as long as the plugin runs.
type File struct {
	mu     sync.Mutex
	memory document
}

// New returns the file of the choices.
func New() *File {
	return &File{mu: sync.Mutex{}, memory: document{Servers: map[string][]string{}}}
}

// GetChoices returns the choices made at the sync server at the address.
func (f *File) GetChoices(address string) *Choices {
	normalized, err := syncprotocol.NormalizeAddress(address)
	if err != nil {
		normalized = address
	}
	return &Choices{file: f, server: normalized}
}

// Choices are the choices made at one sync server.
type Choices struct {
	file   *File
	server string
}

// IsChosen reports whether the account chose Numen Sync at the server.
func (c *Choices) IsChosen(_ context.Context, account string) (bool, error) {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	stored, err := c.file.read()
	if err != nil {
		return false, err
	}
	return slices.Contains(stored.Servers[c.server], account), nil
}

// Choose records that the account chose Numen Sync at the server.
func (c *Choices) Choose(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool {
		if slices.Contains(stored.Servers[c.server], account) {
			return false
		}
		stored.Servers[c.server] = append(stored.Servers[c.server], account)
		return true
	})
}

// Clear forgets the choice of the account at the server.
func (c *Choices) Clear(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool {
		accounts := stored.Servers[c.server]
		if !slices.Contains(accounts, account) {
			return false
		}
		if left := slices.DeleteFunc(slices.Clone(accounts), func(one string) bool { return one == account }); len(left) > 0 {
			stored.Servers[c.server] = left
		} else {
			delete(stored.Servers, c.server)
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
	stored := document{Servers: map[string][]string{}}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stored, nil
	}
	if err != nil {
		return stored, fmt.Errorf("read the choices of Numen Sync: %w", err)
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		return document{Servers: map[string][]string{}}, fmt.Errorf("read the choices of Numen Sync: %w", err)
	}
	if stored.Servers == nil {
		stored.Servers = map[string][]string{}
	}
	return stored, nil
}

func (f *File) write(stored document) error {
	path, isGranted := getPath()
	if !isGranted {
		f.memory = stored
		return nil
	}
	content, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("write the choices of Numen Sync: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, fileMode); err != nil {
		return fmt.Errorf("write the choices of Numen Sync: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("write the choices of Numen Sync: %w", err)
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
	servers := make(map[string][]string, len(stored.Servers))
	for server, accounts := range stored.Servers {
		servers[server] = slices.Clone(accounts)
	}
	return document{Servers: servers}
}

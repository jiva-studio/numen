// Package datafile keeps, in the data folder the host grants the plugin, the accounts whose person chose to use each server
// address, and the deletions of an account that were sent and not answered yet at each server address.
// Where the host grants no folder, they last as long as the plugin runs.
package datafile

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

const (
	fileName = "account.json"
	fileMode = 0o600
	dirMode  = 0o700
)

// document is the stored form. SignedIn holds, per server address and chosen account, the signing key in hex of the device that
// signed in last since the choice: empty for none yet, absent for a choice an earlier version recorded.
// Deletions are those without an answer of the server, Confirmed those the core does not know of yet.
type document struct {
	Chosen    map[string][]string          `json:"chosen,omitempty"`
	Deletions map[string][]string          `json:"deletions,omitempty"`
	Confirmed map[string][]string          `json:"confirmed,omitempty"`
	SignedIn  map[string]map[string]string `json:"signedIn,omitempty"`
}

// File is the data file of the plugin. It reads the data folder from getDir at each call, so the folder the host grants
// is the one in force.
type File struct {
	mu     sync.Mutex
	memory document
	getDir func() (string, error)
}

// New opens nothing: getDir is called at each read and write.
func New(getDir func() (string, error)) *File {
	return &File{mu: sync.Mutex{}, memory: newDocument(), getDir: getDir}
}

func normalize(address string) string {
	normalized, err := accountprotocol.NormalizeAddress(address)
	if err != nil {
		return address
	}
	return normalized
}

// GetChoices returns the choices made at the account server at the address.
func (f *File) GetChoices(address string) *Choices {
	return &Choices{file: f, server: normalize(address)}
}

// Choices are the accounts whose person chose on this device to use one account server.
type Choices struct {
	file   *File
	server string
}

// IsChosen reports whether the person chose to use the server for the account.
func (c *Choices) IsChosen(_ context.Context, account string) (bool, error) {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	stored, err := c.file.read()
	return slices.Contains(stored.Chosen[c.server], account), err
}

// Choose records that the person chose to use the server for the account.
func (c *Choices) Choose(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool {
		if !addAccount(stored.Chosen, c.server, account) {
			return false
		}
		stored.setSignedIn(c.server, account, "")
		return true
	})
}

// IsNewChoice reports whether no device signed in for the account since the person chose the server for it.
func (c *Choices) IsNewChoice(_ context.Context, account string) (bool, error) {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	stored, err := c.file.read()
	device, isRecorded := stored.SignedIn[c.server][account]
	return isRecorded && device == "", err
}

// RecordSignIn records that the device of the key signed in for the account. It changes nothing for an account that is not chosen.
func (c *Choices) RecordSignIn(_ context.Context, account string, deviceSignKey []byte) error {
	device := hex.EncodeToString(deviceSignKey)
	return c.file.change(func(stored *document) bool {
		if !slices.Contains(stored.Chosen[c.server], account) || stored.SignedIn[c.server][account] == device {
			return false
		}
		stored.setSignedIn(c.server, account, device)
		return true
	})
}

// ForgetDeleted forgets the choice of an account the server deleted. A choice that another device key signed in with stays, as a
// new one: the identity was restored on this device since, which opens the account again. While a deletion this device sent waits for
// its answer nothing changes.
func (c *Choices) ForgetDeleted(_ context.Context, account string, deviceSignKey []byte) error {
	device := hex.EncodeToString(deviceSignKey)
	return c.file.change(func(stored *document) bool {
		if slices.Contains(stored.Deletions[c.server], account) {
			return false
		}
		if last := stored.SignedIn[c.server][account]; last != "" && last != device {
			stored.setSignedIn(c.server, account, "")
			return true
		}
		return stored.removeChoice(c.server, account)
	})
}

// GetDeletions returns the deletions of the account server at the address.
func (f *File) GetDeletions(address string) *Deletions {
	return &Deletions{file: f, server: normalize(address)}
}

// Deletions are the deletions of accounts sent to one server and not finished on this device yet.
type Deletions struct {
	file   *File
	server string
}

// MarkDeletion records that the device sent the deletion of the account.
func (d *Deletions) MarkDeletion(_ context.Context, account string) error {
	return d.file.change(func(stored *document) bool { return addAccount(stored.Deletions, d.server, account) })
}

func (d *document) setSignedIn(server, account, device string) {
	if d.SignedIn[server] == nil {
		d.SignedIn[server] = map[string]string{}
	}
	d.SignedIn[server][account] = device
}

func (d *document) removeChoice(server, account string) bool {
	delete(d.SignedIn[server], account)
	if len(d.SignedIn[server]) == 0 {
		delete(d.SignedIn, server)
	}
	return removeAccount(d.Chosen, server, account)
}

func addAccount(servers map[string][]string, server, account string) bool {
	if slices.Contains(servers[server], account) {
		return false
	}
	servers[server] = append(servers[server], account)
	return true
}

// IsDeletionPending reports whether a deletion of the account waits for the answer of the server.
func (d *Deletions) IsDeletionPending(_ context.Context, account string) (bool, error) {
	d.file.mu.Lock()
	defer d.file.mu.Unlock()
	stored, err := d.file.read()
	return slices.Contains(stored.Deletions[d.server], account), err
}

// ConfirmDeletion records that the server deleted the account and forgets the choice of the server for it.
func (d *Deletions) ConfirmDeletion(_ context.Context, account string) error {
	return d.file.change(func(stored *document) bool {
		isWaiting := removeAccount(stored.Deletions, d.server, account)
		isChosen := stored.removeChoice(d.server, account)
		return addAccount(stored.Confirmed, d.server, account) || isWaiting || isChosen
	})
}

// IsDeletionConfirmed reports whether the server deleted the account and the core does not know of it yet.
func (d *Deletions) IsDeletionConfirmed(_ context.Context, account string) (bool, error) {
	d.file.mu.Lock()
	defer d.file.mu.Unlock()
	stored, err := d.file.read()
	return slices.Contains(stored.Confirmed[d.server], account), err
}

// ClearDeletion is a no-op for an account with no deletion on record at this server.
func (d *Deletions) ClearDeletion(_ context.Context, account string) error {
	return d.file.change(func(stored *document) bool {
		isWaiting := removeAccount(stored.Deletions, d.server, account)
		return removeAccount(stored.Confirmed, d.server, account) || isWaiting
	})
}

func removeAccount(servers map[string][]string, server, account string) bool {
	accounts := servers[server]
	if !slices.Contains(accounts, account) {
		return false
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="an empty list of accounts at a server reads as no account there"
	if left := slices.DeleteFunc(slices.Clone(accounts), func(one string) bool { return one == account }); len(left) > 0 {
		servers[server] = left
	} else {
		delete(servers, server)
	}
	return true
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
	path, isGranted := f.getPath()
	if !isGranted {
		return cloneDocument(f.memory), nil
	}
	stored := newDocument()
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stored, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="every caller drops the document that comes with a read error"
		return stored, fmt.Errorf("read the data of Numen Account: %w", err)
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="every caller drops the document that comes with a read error"
		return newDocument(), fmt.Errorf("read the data of Numen Account: %w", err)
	}
	if stored.Chosen == nil {
		stored.Chosen = map[string][]string{}
	}
	if stored.Deletions == nil {
		stored.Deletions = map[string][]string{}
	}
	if stored.Confirmed == nil {
		stored.Confirmed = map[string][]string{}
	}
	if stored.SignedIn == nil {
		stored.SignedIn = map[string]map[string]string{}
	}
	return stored, nil
}

func (f *File) write(stored document) error {
	path, isGranted := f.getPath()
	if !isGranted {
		f.memory = cloneDocument(stored)
		return nil
	}
	content, err := json.Marshal(stored)
	// gomutants:disable-next-line BRANCH_IF reason="json.Marshal never fails on maps of strings, numbers and string lists"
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
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("write the data of Numen Account: %w", err)
	}
	return nil
}

func (f *File) getPath() (string, bool) {
	dir, err := f.getDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, fileName), true
}

func newDocument() document {
	return document{Chosen: map[string][]string{}, Deletions: map[string][]string{}, Confirmed: map[string][]string{}, SignedIn: map[string]map[string]string{}}
}

func cloneDocument(stored document) document {
	signedIn := make(map[string]map[string]string, len(stored.SignedIn))
	for server, devices := range stored.SignedIn {
		signedIn[server] = maps.Clone(devices)
	}
	return document{Chosen: cloneServers(stored.Chosen), Deletions: cloneServers(stored.Deletions), Confirmed: cloneServers(stored.Confirmed), SignedIn: signedIn}
}

func cloneServers(servers map[string][]string) map[string][]string {
	cloned := make(map[string][]string, len(servers))
	for server, accounts := range servers {
		cloned[server] = slices.Clone(accounts)
	}
	return cloned
}

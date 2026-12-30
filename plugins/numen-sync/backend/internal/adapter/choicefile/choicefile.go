// Package choicefile keeps, in the data folder the host grants the plugin, what the person chose on this device: the
// identities that chose Numen Sync at each sync server address, the restored devices that counted as that choice, and the declared
// data that is turned off.
package choicefile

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
	fileName = "choices.json"
	fileMode = 0o600
	dirMode  = 0o700
)

// unknownDevice stands for the device key of a sign-in before a restore, which an earlier version did not record.
const unknownDevice = "unknown"

// document is the stored form: the account fingerprints that chose Numen Sync and those whose deletion of the cloud data waits for
// an answer, per normalized server address, and the signing keys in hex of the devices whose restore was recorded as a choice.
// SignedIn holds, per server address and account, the signing key in hex of the device that signed in last since the choice:
// empty for none yet, absent for a choice an earlier version recorded.
type document struct {
	Servers   map[string][]string          `json:"servers"`
	Restored  []string                     `json:"restored,omitempty"`
	Deletions map[string][]string          `json:"deletions,omitempty"`
	SignedIn  map[string]map[string]string `json:"signedIn,omitempty"`
}

// File is the file of the choices. It reads the data folder from getDir at each call, so the folder the host grants is
// the one in force; where the host grants none, the choices last as long as the plugin runs.
type File struct {
	mu       sync.Mutex
	memory   document
	getDir   func() (string, error)
	switches *Switches
}

// New opens nothing: getDir is called at each read and write.
func New(getDir func() (string, error)) *File {
	return &File{mu: sync.Mutex{}, memory: newDocument(), getDir: getDir, switches: newSwitches(getDir)}
}

// GetSwitches returns the switches of the declared data, one for all the servers.
func (f *File) GetSwitches() *Switches { return f.switches }

// GetChoices returns the choices made at the sync server at the address.
func (f *File) GetChoices(address string) *Choices {
	normalized, err := accountprotocol.NormalizeAddress(address)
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
	return c.isListed(func(stored document) map[string][]string { return stored.Servers }, account)
}

// Choose records that the account chose Numen Sync at the server.
func (c *Choices) Choose(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool { return stored.addChoice(c.server, account) })
}

// ChooseRestored records that the account chose Numen Sync at the server, the first time it is called for the device at any
// server. A later call changes nothing, also after the choice was cleared.
func (c *Choices) ChooseRestored(_ context.Context, account string, deviceSignKey []byte) error {
	device := hex.EncodeToString(deviceSignKey)
	return c.file.change(func(stored *document) bool {
		if slices.Contains(stored.Restored, device) {
			return false
		}
		stored.Restored = append(stored.Restored, device)
		if _, isRecorded := stored.SignedIn[c.server][account]; !stored.addChoice(c.server, account) && !isRecorded {
			stored.setSignedIn(c.server, account, unknownDevice)
		}
		return true
	})
}

// IsNewChoice reports whether no device signed in for the account since it chose Numen Sync at the server.
func (c *Choices) IsNewChoice(_ context.Context, account string) (bool, error) {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	stored, err := c.file.read()
	if err != nil {
		return false, err
	}
	device, isRecorded := stored.SignedIn[c.server][account]
	return isRecorded && device == "", nil
}

// RecordSignIn records that the device of the key signed in for the account. It changes nothing for an account that did not
// choose Numen Sync.
func (c *Choices) RecordSignIn(_ context.Context, account string, deviceSignKey []byte) error {
	device := hex.EncodeToString(deviceSignKey)
	return c.file.change(func(stored *document) bool {
		if !slices.Contains(stored.Servers[c.server], account) || stored.SignedIn[c.server][account] == device {
			return false
		}
		stored.setSignedIn(c.server, account, device)
		return true
	})
}

// ForgetDeleted forgets the choice of an account that was deleted. A choice that another device key signed in with stays, as a
// new one: the identity was restored on this device since, which opens the account again.
func (c *Choices) ForgetDeleted(_ context.Context, account string, deviceSignKey []byte) error {
	device := hex.EncodeToString(deviceSignKey)
	return c.file.change(func(stored *document) bool {
		if last := stored.SignedIn[c.server][account]; last != "" && last != device {
			stored.setSignedIn(c.server, account, "")
			return true
		}
		return stored.removeChoice(c.server, account)
	})
}

// MarkDeletion records that the device sent the deletion of the cloud data of the account at the server.
func (c *Choices) MarkDeletion(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool { return addAccount(stored.Deletions, c.server, account) })
}

// IsDeletionPending reports whether a deletion of the cloud data of the account at the server waits to be finished.
func (c *Choices) IsDeletionPending(_ context.Context, account string) (bool, error) {
	return c.isListed(func(stored document) map[string][]string { return stored.Deletions }, account)
}

// ClearDeletion forgets the deletion of the account at the server.
func (c *Choices) ClearDeletion(_ context.Context, account string) error {
	return c.file.change(func(stored *document) bool { return removeAccount(stored.Deletions, c.server, account) })
}

func (c *Choices) isListed(list func(stored document) map[string][]string, account string) (bool, error) {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	stored, err := c.file.read()
	if err != nil {
		return false, err
	}
	return slices.Contains(list(stored)[c.server], account), nil
}

func (d *document) addChoice(server, account string) bool {
	if !addAccount(d.Servers, server, account) {
		return false
	}
	d.setSignedIn(server, account, "")
	return true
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
	return removeAccount(d.Servers, server, account)
}

func addAccount(servers map[string][]string, server, account string) bool {
	if slices.Contains(servers[server], account) {
		return false
	}
	servers[server] = append(servers[server], account)
	return true
}

func removeAccount(servers map[string][]string, server, account string) bool {
	accounts := servers[server]
	if !slices.Contains(accounts, account) {
		return false
	}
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
		return stored, fmt.Errorf("read the choices of Numen Sync: %w", err)
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		return newDocument(), fmt.Errorf("read the choices of Numen Sync: %w", err)
	}
	if stored.Servers == nil {
		stored.Servers = map[string][]string{}
	}
	if stored.Deletions == nil {
		stored.Deletions = map[string][]string{}
	}
	if stored.SignedIn == nil {
		stored.SignedIn = map[string]map[string]string{}
	}
	return stored, nil
}

func (f *File) write(stored document) error {
	path, isGranted := f.getPath()
	if !isGranted {
		f.memory = stored
		return nil
	}
	content, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := replaceFile(path, content); err != nil {
		return fmt.Errorf("write the choices of Numen Sync: %w", err)
	}
	return nil
}

func replaceFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, fileMode); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func (f *File) getPath() (string, bool) {
	dir, err := f.getDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, fileName), true
}

func newDocument() document {
	return document{Servers: map[string][]string{}, Restored: nil, Deletions: map[string][]string{}, SignedIn: map[string]map[string]string{}}
}

func cloneDocument(stored document) document {
	signedIn := make(map[string]map[string]string, len(stored.SignedIn))
	for server, devices := range stored.SignedIn {
		signedIn[server] = maps.Clone(devices)
	}
	return document{Servers: cloneServers(stored.Servers), Restored: slices.Clone(stored.Restored), Deletions: cloneServers(stored.Deletions), SignedIn: signedIn}
}

func cloneServers(servers map[string][]string) map[string][]string {
	cloned := make(map[string][]string, len(servers))
	for server, accounts := range servers {
		cloned[server] = slices.Clone(accounts)
	}
	return cloned
}

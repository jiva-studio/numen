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
	"strings"
	"sync"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

const switchesFileName = "data-switches.json"

type switchesDocument struct {
	Entries []switchDocument `json:"entries"`
}

type switchDocument struct {
	Owner string `json:"owner,omitempty"`
	ID    string `json:"id"`
	IsOff bool   `json:"isOff,omitempty"`
	Offs  int    `json:"offs,omitempty"`
}

// Switches is the file of the switches of the declared data, in the data folder the host grants the plugin; where it
// grants none, the switches last as long as the plugin runs.
type Switches struct {
	mu     sync.Mutex
	memory switchesDocument
	getDir func() (string, error)
}

// NewSwitches opens nothing: getDir is called at each read and write.
func NewSwitches(getDir func() (string, error)) *Switches {
	return &Switches{mu: sync.Mutex{}, memory: switchesDocument{Entries: nil}, getDir: getDir}
}

// ReadSwitches returns the switches that were ever turned; every other entry is on.
func (s *Switches) ReadSwitches(context.Context) (map[vaultlink.DataKey]vaultlink.DataSwitch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.read()
	if err != nil {
		return nil, err
	}
	switches := make(map[vaultlink.DataKey]vaultlink.DataSwitch, len(stored.Entries))
	for _, one := range stored.Entries {
		switches[vaultlink.DataKey{Owner: one.Owner, ID: one.ID}] = vaultlink.DataSwitch{IsOff: one.IsOff, Offs: one.Offs}
	}
	return switches, nil
}

// SetSwitch turns the entry on or off.
func (s *Switches) SetSwitch(_ context.Context, key vaultlink.DataKey, isOn bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.read()
	if err != nil {
		return err
	}
	at := slices.IndexFunc(stored.Entries, func(one switchDocument) bool { return one.Owner == key.Owner && one.ID == key.ID })
	if at < 0 {
		at = len(stored.Entries)
		stored.Entries = append(stored.Entries, switchDocument{Owner: key.Owner, ID: key.ID, IsOff: false, Offs: 0})
	}
	entry := &stored.Entries[at]
	if entry.IsOff != isOn {
		return nil
	}
	entry.IsOff = !isOn
	if !isOn {
		entry.Offs++
	}
	slices.SortFunc(stored.Entries, func(a, b switchDocument) int {
		return strings.Compare(a.Owner+"/"+a.ID, b.Owner+"/"+b.ID)
	})
	return s.write(stored)
}

func (s *Switches) read() (switchesDocument, error) {
	path, isGranted := s.getPath()
	if !isGranted {
		return switchesDocument{Entries: slices.Clone(s.memory.Entries)}, nil
	}
	var stored switchesDocument
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stored, nil
	}
	if err != nil {
		return stored, fmt.Errorf("read the switches of Numen Sync: %w", err)
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		return switchesDocument{Entries: nil}, fmt.Errorf("read the switches of Numen Sync: %w", err)
	}
	return stored, nil
}

func (s *Switches) write(stored switchesDocument) error {
	path, isGranted := s.getPath()
	if !isGranted {
		s.memory = stored
		return nil
	}
	content, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := replaceFile(path, content); err != nil {
		return fmt.Errorf("write the switches of Numen Sync: %w", err)
	}
	return nil
}

func (s *Switches) getPath() (string, bool) {
	dir, err := s.getDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, switchesFileName), true
}

// Package credfile keeps fallback credentials in a locked JSON or encrypted file under a settings folder.
package credfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// The fallback file is a flat JSON object keyed by the same entry names as the keychain.
const (
	credentialsDir     = "credentials"
	credentialsFile    = "credentials.json"
	credentialsDirPerm = 0o700
	singleSlot         = 1
)

// ErrFileBackendNotConfirmed is returned when a key would go to the credentials file and the app has chosen neither a passphrase nor a plaintext file.
var ErrFileBackendNotConfirmed = errors.New("this machine has no keychain: choose a passphrase or a plaintext credentials file first")

var errEmptyPassphrase = errors.New("the passphrase is empty")

// PassphraseSource asks the user for the passphrase of the credentials file.
type PassphraseSource interface {
	GetPassphrase(ctx context.Context) (string, error)
}

// Store keeps credentials in <dir>/credentials/credentials.json, either as plaintext JSON or encrypted with a passphrase.
type Store struct {
	dir        string
	writer     chan struct{}
	wait       machine.Wait
	kdf        kdfParams
	warn       func(string)
	mu         sync.Mutex
	fileMode   domainkeyfile.Mode
	source     PassphraseSource
	passphrase string
	hasWarned  bool
}

// New returns a credentials file store rooted under dir.
func New(dir string, wait machine.Wait) *Store {
	return &Store{dir: dir, wait: wait, writer: make(chan struct{}, singleSlot)}
}

// GetPath returns the path to the credentials file.
func (s *Store) GetPath() string {
	return filepath.Join(s.dir, credentialsDir, credentialsFile)
}

// Read returns the key stored under name in the credentials file.
func (s *Store) Read(ctx context.Context, name string) (string, error) {
	entries, err := s.readEntries(ctx)
	if err != nil {
		return "", err
	}
	key, found := entries[name]
	if !found {
		return "", fmt.Errorf("%w: %q", plugin.ErrNoKey, name)
	}
	return key, nil
}

// Write stores key under name in the credentials file.
func (s *Store) Write(ctx context.Context, name, key string) error {
	mode := s.GetMode()
	if mode == domainkeyfile.Unset {
		return ErrFileBackendNotConfirmed
	}
	if mode == domainkeyfile.Plaintext {
		s.warnPlaintext()
	}
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		entries[name] = key
		return s.writeEntries(ctx, entries, mode)
	})
}

// Remove deletes name from the credentials file.
func (s *Store) Remove(ctx context.Context, name string) error {
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		if _, found := entries[name]; !found {
			return fmt.Errorf("%w: %q", plugin.ErrNoKey, name)
		}
		delete(entries, name)
		mode := s.GetMode()
		if mode == domainkeyfile.Unset {
			mode = domainkeyfile.Plaintext
		}
		return s.writeEntries(ctx, entries, mode)
	})
}

// Check reads the credentials file with the passphrase the source gives, so that a wrong passphrase
// fails here and a right one is kept for the keys that follow.
func (s *Store) Check(ctx context.Context) error {
	_, err := s.readEntries(ctx)
	return err
}

// UsePlaintext records the explicit choice of a plaintext credentials file.
func (s *Store) UsePlaintext() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = domainkeyfile.Plaintext, nil, ""
}

// UsePassphrase records the choice of a credentials file encrypted with a passphrase that the source supplies.
func (s *Store) UsePassphrase(source PassphraseSource) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = domainkeyfile.Passphrase, source, ""
}

// GetMode returns the active credentials file mode.
func (s *Store) GetMode() domainkeyfile.Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileMode
}

// GetState returns the state of the credentials file while it is the active backend.
func (s *Store) GetState() domainkeyfile.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := domainkeyfile.State{IsInUse: true, Mode: s.fileMode, IsLocked: false}
	if s.fileMode == domainkeyfile.Passphrase {
		state.IsLocked = s.passphrase == ""
	}
	return state
}

// GetLeftoverState returns the state of a locked encrypted credentials file while the system keychain is reachable.
func (s *Store) GetLeftoverState() domainkeyfile.State {
	s.mu.Lock()
	mode, hasPass := s.fileMode, s.passphrase != ""
	s.mu.Unlock()
	if mode != domainkeyfile.Passphrase || hasPass || !isFileEncrypted(s.GetPath()) {
		return domainkeyfile.State{}
	}
	return domainkeyfile.State{IsInUse: true, Mode: domainkeyfile.Passphrase, IsLocked: true}
}

// IsPlaintext reports whether an unencrypted credentials file exists on disk.
func (s *Store) IsPlaintext() bool {
	return isFilePlaintext(s.GetPath())
}

// ChangeMode reads the keys the file holds with the mode in force, calls apply to change the mode, and
// writes the keys again in the new mode. A file that cannot be read or written again keeps its mode.
func (s *Store) ChangeMode(ctx context.Context, apply func()) error {
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		s.mu.Lock()
		keptMode, keptSource, keptPass := s.fileMode, s.source, s.passphrase
		s.mu.Unlock()
		apply()
		if len(entries) == 0 {
			return nil
		}
		if err := s.writeEntries(ctx, entries, s.GetMode()); err != nil {
			s.mu.Lock()
			s.fileMode, s.source, s.passphrase = keptMode, keptSource, keptPass
			s.mu.Unlock()
			return err
		}
		return nil
	})
}

// Drain reads every key from the credentials file, passes each to move, and removes the file once all succeed.
func (s *Store) Drain(ctx context.Context, move func(name, key string) error) error {
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		for name, key := range entries {
			if err := move(name, key); err != nil {
				return err
			}
		}
		if err := os.Remove(s.GetPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the credentials file: %w", err)
		}
		return nil
	})
}

func (s *Store) readEntries(ctx context.Context) (map[string]string, error) {
	raw, err := os.ReadFile(s.GetPath())
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the credentials file: %w", err)
	}
	if IsEncryptedFile(raw) {
		passphrase, err := s.getPassphrase(ctx)
		if err != nil {
			return nil, err
		}
		entries, err := decryptEntries(raw, passphrase)
		if errors.Is(err, ErrWrongPassphrase) {
			s.mu.Lock()
			s.passphrase = ""
			s.mu.Unlock()
		}
		return entries, err
	}
	entries := map[string]string{}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("read the credentials file: it is not one JSON object of texts: %s", describeJSONSyntax(err))
	}
	if len(entries) > 0 && s.GetMode() == domainkeyfile.Passphrase {
		return nil, ErrPlaintextCredentials
	}
	return entries, nil
}

func (s *Store) writeEntries(ctx context.Context, entries map[string]string, mode domainkeyfile.Mode) error {
	var (
		content []byte
		err     error
	)
	if mode != domainkeyfile.Passphrase {
		content, err = json.Marshal(entries)
	} else {
		var passphrase string
		passphrase, err = s.getPassphrase(ctx)
		if err == nil {
			content, err = encryptEntries(entries, passphrase, getKDFParams(s.kdf))
		}
	}
	if err != nil {
		return fmt.Errorf("write the credentials file: %w", err)
	}
	target := s.GetPath()
	folder := filepath.Dir(target)
	if err := os.MkdirAll(folder, credentialsDirPerm); err != nil {
		return fmt.Errorf("write the credentials file: %w", err)
	}
	if err := os.Chmod(folder, credentialsDirPerm); err != nil {
		return fmt.Errorf("write the credentials file: %w", err)
	}
	if err := atomicfile.WriteFile(target, bytes.NewReader(content), 0o600); err != nil {
		return fmt.Errorf("write the credentials file: %w", err)
	}
	return nil
}

func (s *Store) warnPlaintext() {
	s.mu.Lock()
	hasWarned := s.hasWarned
	s.hasWarned = true
	warn := s.warn
	s.mu.Unlock()
	if hasWarned {
		return
	}
	if warn == nil {
		warn = func(text string) { fmt.Fprintln(os.Stderr, "numen: "+text) }
	}
	warn(domainkeyfile.WarningPlaintext)
}

func (s *Store) getPassphrase(ctx context.Context) (string, error) {
	s.mu.Lock()
	passphrase, source := s.passphrase, s.source
	s.mu.Unlock()
	if passphrase != "" {
		return passphrase, nil
	}
	if source == nil {
		return "", ErrFileBackendNotConfirmed
	}
	passphrase, err := source.GetPassphrase(ctx)
	if err != nil {
		return "", err
	}
	if passphrase == "" {
		return "", errEmptyPassphrase
	}
	s.mu.Lock()
	s.passphrase = passphrase
	s.mu.Unlock()
	return passphrase, nil
}

func isFileEncrypted(path string) bool {
	raw, err := os.ReadFile(path)
	return err == nil && IsEncryptedFile(raw)
}

func isFilePlaintext(path string) bool {
	raw, err := os.ReadFile(path)
	return err == nil && !IsEncryptedFile(raw)
}

func describeJSONSyntax(err error) string {
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		return fmt.Sprintf("invalid JSON at byte %d", syntax.Offset)
	}
	return "a value has the wrong type"
}

func getKDFParams(params kdfParams) kdfParams {
	if params == (kdfParams{}) {
		return getDefaultKDFParams()
	}
	return params
}

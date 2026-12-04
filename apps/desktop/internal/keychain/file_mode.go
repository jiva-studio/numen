package keychain

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// ErrFileBackendNotConfirmed is returned when a key would go to the credentials file and the app has chosen neither a passphrase nor a plaintext file.
var ErrFileBackendNotConfirmed = errors.New("this machine has no keychain: choose a passphrase or a plaintext credentials file first")

var errEmptyPassphrase = errors.New("the passphrase is empty")

// PassphraseSource asks the user for the passphrase of the credentials file.
type PassphraseSource interface {
	GetPassphrase(ctx context.Context) (string, error)
}

// FileMode is how the credentials file is kept where the machine has no keychain.
type FileMode int

const (
	FileModeUnset FileMode = iota
	FileModePlaintext
	FileModePassphrase
)

// FileState tells the window whether the credentials file is in use and how it is kept.
// Warning is empty unless the file is in use and holds its keys as plaintext or no mode is chosen yet.
// IsLocked is a passphrase file whose passphrase this run has not been given yet.
type FileState struct {
	IsInUse  bool
	Mode     FileMode
	Warning  string
	IsLocked bool
}

const (
	warningUnset     = "This machine has no system keychain. Numen will not store keys until you choose a passphrase or a plaintext file."
	warningPlaintext = "This machine has no system keychain. Keys are stored as plaintext in the credentials file; anyone who can read your files can read them."
)

// UsePlaintextFile records the explicit choice of a plaintext credentials file.
func (s *Store) UsePlaintextFile() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = FileModePlaintext, nil, ""
}

// UsePassphraseFile records the choice of a credentials file encrypted with a passphrase that the source supplies.
func (s *Store) UsePassphraseFile(source PassphraseSource) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = FileModePassphrase, source, ""
}

// GetFileState returns how this store keeps keys where the keychain cannot be reached. While the keychain is
// reachable, an encrypted file whose passphrase this run has not been given is locked: it can still hold keys
// that move into the keychain once it is unlocked.
func (s *Store) GetFileState(ctx context.Context) (FileState, error) {
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return FileState{}, err
	}
	if isUp {
		return s.getLeftoverFileState(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := FileState{IsInUse: true, Mode: s.fileMode, Warning: "", IsLocked: false}
	switch s.fileMode {
	case FileModeUnset:
		state.Warning = warningUnset
	case FileModePlaintext:
		state.Warning = warningPlaintext
	case FileModePassphrase:
		state.IsLocked = s.passphrase == ""
	}
	return state, nil
}

func (s *Store) getLeftoverFileState() FileState {
	if s.getFileMode() != FileModePassphrase || s.hasPassphrase() || !s.isFileEncrypted() {
		return FileState{}
	}
	return FileState{IsInUse: true, Mode: FileModePassphrase, Warning: "", IsLocked: true}
}

// MoveFileKeys moves the keys of the credentials file into the keychain and removes the file, while the
// keychain is reachable. A key the keychain holds already stays as it is and its copy in the file is dropped.
func (s *Store) MoveFileKeys(ctx context.Context) error {
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil || !isUp || s.dir == "" {
		return err
	}
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		for name, key := range entries {
			if err := s.moveToKeychain(ctx, name, key); err != nil {
				return err
			}
		}
		if err := os.Remove(s.getCredentialsFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the credentials file: %w", err)
		}
		return nil
	})
}

func (s *Store) moveToKeychain(ctx context.Context, name, key string) error {
	_, err := s.getFromKeychain(ctx, name)
	if !errors.Is(err, plugin.ErrNoKey) {
		return err
	}
	_, err = await(ctx, func() (struct{}, error) { return struct{}{}, s.getBackend().Set(name, key) })
	return mapError(name, err)
}

// ChangeFileMode reads the keys the file holds with the mode in force, calls apply to change the mode, and
// writes the keys again in the new mode. A file that cannot be read or written again keeps its mode.
func (s *Store) ChangeFileMode(ctx context.Context, apply func()) error {
	return s.changeEntries(ctx, func() error {
		entries, err := s.readEntries(ctx)
		if err != nil {
			return err
		}
		kept := s.getModeState()
		apply()
		if len(entries) == 0 {
			return nil
		}
		if err := s.writeEntries(ctx, entries, s.getFileMode()); err != nil {
			s.setModeState(kept)
			return err
		}
		return nil
	})
}

type modeState struct {
	mode       FileMode
	source     PassphraseSource
	passphrase string
}

func (s *Store) getModeState() modeState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return modeState{mode: s.fileMode, source: s.source, passphrase: s.passphrase}
}

func (s *Store) setModeState(state modeState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = state.mode, state.source, state.passphrase
}

// CheckFile reads the credentials file with the passphrase the source gives, so that a wrong passphrase
// fails here and a right one is kept for the keys that follow.
func (s *Store) CheckFile(ctx context.Context) error {
	_, err := s.readEntries(ctx)
	return err
}

func (s *Store) getFileMode() FileMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileMode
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
	warn(warningPlaintext)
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

func (s *Store) hasPassphrase() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.passphrase != ""
}

func (s *Store) forgetPassphrase() {
	s.mu.Lock()
	s.passphrase = ""
	s.mu.Unlock()
}

func (s *Store) getKDFParams() kdfParams {
	if s.kdf == (kdfParams{}) {
		return getDefaultKDFParams()
	}
	return s.kdf
}

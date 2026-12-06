package keychain

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// ErrFileBackendNotConfirmed is returned when a key would go to the credentials file and the app has chosen neither a passphrase nor a plaintext file.
var ErrFileBackendNotConfirmed = errors.New("this machine has no keychain: choose a passphrase or a plaintext credentials file first")

var errEmptyPassphrase = errors.New("the passphrase is empty")

// PassphraseSource asks the user for the passphrase of the credentials file.
type PassphraseSource interface {
	GetPassphrase(ctx context.Context) (string, error)
}

// UsePlaintextFile records the explicit choice of a plaintext credentials file.
func (s *Store) UsePlaintextFile() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = domainkeyfile.Plaintext, nil, ""
}

// UsePassphraseFile records the choice of a credentials file encrypted with a passphrase that the source supplies.
func (s *Store) UsePassphraseFile(source PassphraseSource) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMode, s.source, s.passphrase = domainkeyfile.Passphrase, source, ""
}

// GetFileState returns how this store keeps keys where the keychain cannot be reached. While the keychain is
// reachable, an encrypted file whose passphrase this run has not been given is locked: it can still hold keys
// that move into the keychain once it is unlocked.
func (s *Store) GetFileState(ctx context.Context) (domainkeyfile.State, error) {
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return domainkeyfile.State{}, err
	}
	if isUp {
		return s.getLeftoverFileState(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := domainkeyfile.State{IsInUse: true, Mode: s.fileMode, IsLocked: false}
	if s.fileMode == domainkeyfile.Passphrase {
		state.IsLocked = s.passphrase == ""
	}
	return state, nil
}

func (s *Store) getLeftoverFileState() domainkeyfile.State {
	if s.getFileMode() != domainkeyfile.Passphrase || s.hasPassphrase() || !s.isFileEncrypted() {
		return domainkeyfile.State{}
	}
	return domainkeyfile.State{IsInUse: true, Mode: domainkeyfile.Passphrase, IsLocked: true}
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
	mode       domainkeyfile.Mode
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

func (s *Store) getFileMode() domainkeyfile.Mode {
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

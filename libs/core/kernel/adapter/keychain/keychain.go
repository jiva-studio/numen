// Package keychain keeps keys in the system keychain: the Keychain on macOS, the
// Credential Manager on Windows and the Secret Service on Linux.
package keychain

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// service is the name every key of this application is kept under.
const service = "md.numen"

var (
	// ErrFileBackendNotConfirmed is returned when a key would go to the credentials file and the app has chosen neither a passphrase nor a plaintext file.
	ErrFileBackendNotConfirmed = credfile.ErrFileBackendNotConfirmed
	// ErrWrongPassphrase is returned when the passphrase does not open the credentials file, or the file was changed.
	ErrWrongPassphrase = credfile.ErrWrongPassphrase
	// ErrPlaintextCredentials is returned when the person chose a passphrase and the credentials file holds plaintext entries.
	ErrPlaintextCredentials = credfile.ErrPlaintextCredentials

	errEmptyName = errors.New("a key needs a name")
	errTooLong   = errors.New("the value is too long")
)

// maxValueBytes is the longest value a store keeps, in bytes: the smallest limit of the system
// keychains (2560 on Windows). The file keeps the same limit, so a file moved between machines
// stays valid.
const maxValueBytes = 2560

// Store keeps keys in the system keychain and, where the machine has none, in a file next to the settings file.
// A store made by NewStore probes the keychain until it is reached. While it is reachable a key found only in the file is moved into the keychain, and a key stored in the keychain is removed from the file.
// A file that cannot be opened for lack of its passphrase is skipped while the keychain is reachable.
// A keychain the session bus forbids this app to reach counts as absent. A keychain that is there and refuses fails the call with port.ErrNoKeyStore, and nothing is written to the file.
// The zero Store is keychain only: a machine without one fails every call with port.ErrNoKeyStore.
type Store struct {
	file    *credfile.Store
	backend keychainBackend

	mu           sync.Mutex
	isKeychainUp bool
	probe        *probeCall
}

// keychainBackend is the keychain a store calls. The system keychain is the default.
type keychainBackend interface {
	Get(name string) (string, error)
	Set(name, key string) error
	Delete(name string) error
}

type systemKeychain struct{}

func (systemKeychain) Get(name string) (string, error) { return keyring.Get(service, name) }
func (systemKeychain) Set(name, key string) error      { return keyring.Set(service, name, key) }
func (systemKeychain) Delete(name string) error        { return keyring.Delete(service, name) }

func (s *Store) getBackend() keychainBackend {
	if s.backend == nil {
		return systemKeychain{}
	}
	return s.backend
}

// probeCall is one probe of the keychain that every caller waiting for the answer shares.
type probeCall struct {
	finished chan struct{}
	isUp     bool
	err      error
}

// singleSlot is the buffer capacity for one-shot call outcomes.
const singleSlot = 1

// NewStore returns a store that keeps keys in the system keychain, and in
// <dir>/credentials/credentials.json where the keychain cannot be reached. dir is the folder of
// the settings file.
func NewStore(dir string, wait machine.Wait) *Store {
	var file *credfile.Store
	if dir != "" {
		file = credfile.New(dir, wait)
	}
	return &Store{file: file}
}

// UsePlaintextFile records the explicit choice of a plaintext credentials file.
func (s *Store) UsePlaintextFile() {
	if s.file != nil {
		s.file.UsePlaintext()
	}
}

// UsePassphraseFile records the choice of a credentials file encrypted with a passphrase that the source supplies.
func (s *Store) UsePassphraseFile(source credfile.PassphraseSource) {
	if s.file != nil {
		s.file.UsePassphrase(source)
	}
}

// GetFileState returns how this store keeps keys where the keychain cannot be reached. While the keychain is
// reachable, an encrypted file whose passphrase this run has not been given is locked: it can still hold keys
// that move into the keychain once it is unlocked.
func (s *Store) GetFileState(ctx context.Context) (domainkeyfile.State, error) {
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return domainkeyfile.State{}, err
	}
	if s.file == nil {
		return domainkeyfile.State{}, nil
	}
	if isUp {
		return s.file.GetLeftoverState(), nil
	}
	return s.file.GetState(), nil
}

// MoveFileKeys moves the keys of the credentials file into the keychain and removes the file, while the
// keychain is reachable. A key the keychain holds already stays as it is and its copy in the file is dropped.
func (s *Store) MoveFileKeys(ctx context.Context) error {
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil || !isUp || s.file == nil {
		return err
	}
	return s.file.Drain(ctx, func(name, key string) error {
		return s.moveToKeychain(ctx, name, key)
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
	if s.file == nil {
		apply()
		return nil
	}
	return s.file.ChangeMode(ctx, apply)
}

// CheckFile reads the credentials file with the passphrase the source gives, so that a wrong passphrase
// fails here and a right one is kept for the keys that follow.
func (s *Store) CheckFile(ctx context.Context) error {
	if s.file == nil {
		return nil
	}
	return s.file.Check(ctx)
}

// GetKey returns the key stored under the name: the one in the keychain, or the one in the file.
// A key found only in the file while the keychain is reachable is moved into the keychain.
func (s *Store) GetKey(ctx context.Context, name string) (string, error) {
	if err := checkName(ctx, name); err != nil {
		return "", err
	}
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return "", err
	}
	if !isUp {
		return s.file.Read(ctx, name)
	}
	key, err := s.getFromKeychain(ctx, name)
	if !errors.Is(err, plugin.ErrNoKey) || s.file == nil {
		return key, err
	}
	return s.moveFromFile(ctx, name, err)
}

func (s *Store) moveFromFile(ctx context.Context, name string, errNoKey error) (string, error) {
	key, err := s.file.Read(ctx, name)
	if isFileLocked(err) {
		return "", errNoKey
	}
	if err != nil {
		return "", err
	}
	_, err = await(ctx, func() (struct{}, error) { return struct{}{}, s.getBackend().Set(name, key) })
	if err = mapError(name, err); err != nil {
		return "", err
	}
	if err := s.removeStaleCopy(ctx, name); err != nil {
		return "", err
	}
	return key, nil
}

// SetKey stores the key under the name and replaces the one already there. A key over the limit of
// the smallest keychain is refused and stored nowhere.
func (s *Store) SetKey(ctx context.Context, name, key string) error {
	if err := checkName(ctx, name); err != nil {
		return err
	}
	if len(key) > maxValueBytes {
		return fmt.Errorf("%w: a value is over %d bytes, the smallest limit of the system keychains", errTooLong, maxValueBytes)
	}
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return err
	}
	if !isUp {
		return s.file.Write(ctx, name, key)
	}
	_, err = await(ctx, func() (struct{}, error) { return struct{}{}, s.getBackend().Set(name, key) })
	if err = mapError(name, err); err != nil {
		return err
	}
	return s.removeStaleCopy(ctx, name)
}

func (s *Store) removeStaleCopy(ctx context.Context, name string) error {
	if s.file == nil {
		return nil
	}
	if _, err := os.Stat(s.file.GetPath()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := s.file.Remove(ctx, name); !errors.Is(err, plugin.ErrNoKey) && !isFileLocked(err) {
		return err
	}
	return nil
}

func isFileLocked(err error) bool {
	return errors.Is(err, ErrFileBackendNotConfirmed) || errors.Is(err, ErrPassphraseNeeded)
}

// DeleteKey removes the key stored under the name, from the keychain and from the file.
func (s *Store) DeleteKey(ctx context.Context, name string) error {
	if err := checkName(ctx, name); err != nil {
		return err
	}
	isUp, err := s.isKeychainReachable(ctx)
	if err != nil {
		return err
	}
	var failures []error
	hasRemoved := false
	if isUp {
		_, err := await(ctx, func() (struct{}, error) { return struct{}{}, s.getBackend().Delete(name) })
		if err = mapError(name, err); err == nil {
			hasRemoved = true
		} else if !errors.Is(err, plugin.ErrNoKey) {
			failures = append(failures, err)
		}
	}
	if s.file != nil {
		isRemoved, err := s.deleteFromFile(ctx, name, isUp)
		hasRemoved = hasRemoved || isRemoved
		if err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	if !hasRemoved {
		return fmt.Errorf("%w: %q", plugin.ErrNoKey, name)
	}
	return nil
}

func (s *Store) deleteFromFile(ctx context.Context, name string, isKeychainUp bool) (bool, error) {
	switch err := s.file.Remove(ctx, name); {
	case err == nil:
		return true, nil
	case isKeychainUp && isFileLocked(err), errors.Is(err, plugin.ErrNoKey):
		return false, nil
	default:
		return false, err
	}
}

func (s *Store) isKeychainReachable(ctx context.Context) (bool, error) {
	if s.file == nil {
		return true, nil
	}
	s.mu.Lock()
	if s.isKeychainUp {
		s.mu.Unlock()
		return true, nil
	}
	call := s.probe
	if call == nil {
		call = &probeCall{finished: make(chan struct{})}
		s.probe = call
		go s.runProbe(call)
	}
	s.mu.Unlock()
	select {
	case <-call.finished:
		return call.isUp, call.err
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (s *Store) runProbe(call *probeCall) {
	_, err := s.getBackend().Get(probeName)
	switch {
	case err == nil, errors.Is(err, keyring.ErrNotFound):
		call.isUp = true
	case isKeychainAbsent(err):
	default:
		call.err = mapError(probeName, err)
	}
	s.mu.Lock()
	s.isKeychainUp = call.isUp
	s.probe = nil
	s.mu.Unlock()
	close(call.finished)
}

// probeName is the entry the probe asks the keychain for. No key is kept under it.
const probeName = "probe"

func (s *Store) getFromKeychain(ctx context.Context, name string) (string, error) {
	key, err := await(ctx, func() (string, error) { return s.getBackend().Get(name) })
	if err != nil {
		return "", mapError(name, err)
	}
	return key, nil
}

func await[T any](ctx context.Context, call func() (T, error)) (T, error) {
	type outcome struct {
		value T
		err   error
	}
	results := make(chan outcome, singleSlot)
	go func() {
		value, err := call()
		results <- outcome{value, err}
	}()
	select {
	case result := <-results:
		return result.value, result.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}

func checkName(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if name == "" {
		return errEmptyName
	}
	return nil
}

func mapError(name string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, keyring.ErrNotFound):
		return fmt.Errorf("%w: %q", plugin.ErrNoKey, name)
	default:
		return fmt.Errorf("%w: %w", plugin.ErrNoKeyStore, err)
	}
}

//go:build windows

package licensing

import (
	"context"
	"errors"
	"testing"
)

type fakeRegistryKey struct {
	value    string
	readErr  error
	closeErr error
	gotName  string
	isClosed bool
}

func (k *fakeRegistryKey) GetStringValue(name string) (string, uint32, error) {
	k.gotName = name
	return k.value, 0, k.readErr
}

func (k *fakeRegistryKey) Close() error {
	k.isClosed = true
	return k.closeErr
}

func TestWindowsMachineIDReader(t *testing.T) {
	t.Run("reads and trims MachineGuid from cryptography key", func(t *testing.T) {
		key := &fakeRegistryKey{value: "  8f4b2a10-3c5d-4e6f-9a1b-2c3d4e5f6a7b \r\n"}
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) { return key, nil },
		}

		got, err := reader.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "8f4b2a10-3c5d-4e6f-9a1b-2c3d4e5f6a7b"
		if got != want {
			t.Fatalf("got machine guid %q, want %q", got, want)
		}
		if key.gotName != windowsMachineGUIDValue {
			t.Fatalf("read value %q, want %q", key.gotName, windowsMachineGUIDValue)
		}
		if !key.isClosed {
			t.Fatalf("expected registry key to be closed")
		}
	})

	t.Run("returns error when opening key fails", func(t *testing.T) {
		openErr := errors.New("access denied")
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) { return nil, openErr },
		}

		got, err := reader.read(t.Context())
		if !errors.Is(err, openErr) {
			t.Fatalf("got err %v, want %v", err, openErr)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
	})

	t.Run("returns error and closes key when reading value fails", func(t *testing.T) {
		readErr := errors.New("not found")
		key := &fakeRegistryKey{readErr: readErr}
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) { return key, nil },
		}

		got, err := reader.read(t.Context())
		if !errors.Is(err, readErr) {
			t.Fatalf("got err %v, want %v", err, readErr)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
		if !key.isClosed {
			t.Fatalf("expected registry key to be closed on read error")
		}
	})

	t.Run("returns error when closing key fails", func(t *testing.T) {
		closeErr := errors.New("close failed")
		key := &fakeRegistryKey{value: "8f4b2a10-3c5d-4e6f-9a1b-2c3d4e5f6a7b", closeErr: closeErr}
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) { return key, nil },
		}

		got, err := reader.read(t.Context())
		if !errors.Is(err, closeErr) {
			t.Fatalf("got err %v, want %v", err, closeErr)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
		if !key.isClosed {
			t.Fatalf("expected registry key to be closed")
		}
	})

	t.Run("returns empty when value is blank", func(t *testing.T) {
		key := &fakeRegistryKey{value: "   \n"}
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) { return key, nil },
		}

		got, err := reader.read(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
		if !key.isClosed {
			t.Fatalf("expected registry key to be closed")
		}
	})

	t.Run("propagates cancellation without opening registry", func(t *testing.T) {
		wasOpened := false
		reader := windowsMachineIDReader{
			openKey: func() (windowsRegistryKey, error) {
				wasOpened = true
				return &fakeRegistryKey{value: "unused"}, nil
			},
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		got, err := reader.read(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got err %v, want %v", err, context.Canceled)
		}
		if got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
		if wasOpened {
			t.Fatalf("expected canceled context to skip registry open")
		}
	})
}

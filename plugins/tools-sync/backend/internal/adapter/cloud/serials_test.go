package cloud_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

type memoryPins map[string][]byte

func (m memoryPins) ReadPin(_ context.Context, address string) ([]byte, error) {
	return m[address], nil
}

func (m memoryPins) WritePin(_ context.Context, address string, key []byte) error {
	m[address] = key
	return nil
}

func TestSerials_KeepTheHighestSerialPerServerInThePins(t *testing.T) {
	t.Parallel()
	pins := memoryPins{}
	first := cloud.NewSerials(pins, "https://one.example")

	if got, err := first.ReadSerial(t.Context()); err != nil || got != 0 {
		t.Fatalf("ReadSerial() = %d, %v, want 0", got, err)
	}
	if err := first.WriteSerial(t.Context(), 258); err != nil {
		t.Fatal(err)
	}

	if got, err := cloud.NewSerials(pins, "https://one.example").ReadSerial(t.Context()); err != nil || got != 258 {
		t.Errorf("ReadSerial() = %d, %v, want 258", got, err)
	}
	if got, err := cloud.NewSerials(pins, "https://two.example").ReadSerial(t.Context()); err != nil || got != 0 {
		t.Errorf("another server: ReadSerial() = %d, %v, want 0", got, err)
	}
}

func TestSerials_KeepTheLatestAnnouncementTimePerServerInThePins(t *testing.T) {
	t.Parallel()
	pins := memoryPins{}
	first := cloud.NewSerials(pins, "https://one.example")

	if got, err := first.ReadIssuedAt(t.Context()); err != nil || got != 0 {
		t.Fatalf("ReadIssuedAt() = %d, %v, want 0", got, err)
	}
	if err := first.WriteIssuedAt(t.Context(), 1_800_000_500); err != nil {
		t.Fatal(err)
	}

	if got, err := cloud.NewSerials(pins, "https://one.example").ReadIssuedAt(t.Context()); err != nil || got != 1_800_000_500 {
		t.Errorf("ReadIssuedAt() = %d, %v, want 1800000500", got, err)
	}
	if got, err := cloud.NewSerials(pins, "https://one.example").ReadSerial(t.Context()); err != nil || got != 0 {
		t.Errorf("ReadSerial() = %d, %v, want the serial stored apart", got, err)
	}
	if got, err := cloud.NewSerials(pins, "https://two.example").ReadIssuedAt(t.Context()); err != nil || got != 0 {
		t.Errorf("another server: ReadIssuedAt() = %d, %v, want 0", got, err)
	}
}

// answeringPins answers every read with the bytes and the error it holds and every write with the error it holds.
type answeringPins struct {
	raw      []byte
	readErr  error
	writeErr error
}

func (p answeringPins) ReadPin(context.Context, string) ([]byte, error) { return p.raw, p.readErr }

func (p answeringPins) WritePin(context.Context, string, []byte) error { return p.writeErr }

func TestSerials_ReturnTheFailureOfAReadOfThePins(t *testing.T) {
	t.Parallel()
	failed := errors.New("the pins cannot be read")
	serials := cloud.NewSerials(answeringPins{raw: []byte{0, 0, 0, 0, 0, 0, 0, 9}, readErr: failed}, "https://one.example")

	if got, err := serials.ReadSerial(t.Context()); !errors.Is(err, failed) || got != 0 {
		t.Errorf("ReadSerial() = %d, %v, want 0 and the failure of the pins", got, err)
	}
	if got, err := serials.ReadIssuedAt(t.Context()); !errors.Is(err, failed) || got != 0 {
		t.Errorf("ReadIssuedAt() = %d, %v, want 0 and the failure of the pins", got, err)
	}
}

func TestSerials_RejectAStoredValueThatIsNotEightBytes(t *testing.T) {
	t.Parallel()
	serials := cloud.NewSerials(answeringPins{raw: []byte{1, 2, 3}}, "https://one.example")

	if _, err := serials.ReadSerial(t.Context()); err == nil || !strings.Contains(err.Error(), "has 3 bytes") {
		t.Errorf("ReadSerial() = %v, want the error of 3 bytes", err)
	}
	if _, err := serials.ReadIssuedAt(t.Context()); err == nil || !strings.Contains(err.Error(), "has 3 bytes") {
		t.Errorf("ReadIssuedAt() = %v, want the error of 3 bytes", err)
	}
}

func TestSerials_SkipAWriteWithNoVaultAndReturnAnyOtherFailure(t *testing.T) {
	t.Parallel()
	skipped := cloud.NewSerials(answeringPins{writeErr: fmt.Errorf("write a pin: %w", vaultlink.ErrNoVaults)}, "https://one.example")
	failed := errors.New("the pins cannot be stored")
	failing := cloud.NewSerials(answeringPins{writeErr: failed}, "https://one.example")

	if err := skipped.WriteSerial(t.Context(), 3); err != nil {
		t.Errorf("WriteSerial() with no vault = %v, want nil", err)
	}
	if err := skipped.WriteIssuedAt(t.Context(), 3); err != nil {
		t.Errorf("WriteIssuedAt() with no vault = %v, want nil", err)
	}
	if err := failing.WriteSerial(t.Context(), 3); !errors.Is(err, failed) {
		t.Errorf("WriteSerial() = %v, want the failure of the pins", err)
	}
	if err := failing.WriteIssuedAt(t.Context(), 3); !errors.Is(err, failed) {
		t.Errorf("WriteIssuedAt() = %v, want the failure of the pins", err)
	}
}

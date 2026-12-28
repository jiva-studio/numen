package cloud

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
)

// memoryPins keeps the pins of the device in memory.
type memoryPins map[string][]byte

func (p memoryPins) ReadPin(_ context.Context, name string) ([]byte, error) { return p[name], nil }

func (p memoryPins) WritePin(_ context.Context, name string, value []byte) error {
	p[name] = value
	return nil
}

// newTestRestoreAPI returns the client of a server that serves an epoch key signed by the root key.
func newTestRestoreAPI(t *testing.T, root ed25519.PrivateKey, trusted ed25519.PublicKey, pins memoryPins) (api *RestoreAPI, address string) {
	t.Helper()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	epochKey, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := epochtrust.SignCert(root, epochKey, 7, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.RestoreServiceGetRestoreEpochProcedure, func(w http.ResponseWriter, _ *http.Request) {
		raw, err := wiretest.EncodeMessage(&syncv1.GetRestoreEpochResponse{
			EpochSignKey: cert.EpochKey, EpochSerial: cert.Serial, EpochNotBefore: cert.NotBefore, EpochNotAfter: cert.NotAfter,
			RootSignature: cert.RootSignature,
		})
		writeProtoBytes(t, w, raw, err)
	})
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	return NewRestoreAPI(Config{
		Address: served.URL, HTTP: served.Client(), Token: func() string { return "session-token" }, Roots: Roots{trusted},
		Now: func() time.Time { return now }, Serials: NewSerials(pins, served.URL),
	}), served.URL
}

func newRootKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

func TestRestoreAPI_ReturnsUntrustedForAnAnnouncementOfAnUnknownRoot(t *testing.T) {
	t.Parallel()
	_, unknown := newRootKey(t)
	trusted, _ := newRootKey(t)
	api, _ := newTestRestoreAPI(t, unknown, trusted, memoryPins{})

	id, err := api.GetRestoreID(t.Context())

	if !errors.Is(err, restore.ErrEpochUntrusted) || id != nil {
		t.Errorf("GetRestoreID = %x, %v, want ErrEpochUntrusted", id, err)
	}
}

func TestRestoreAPI_KeepsTheSerialOfTheCertificateOfTheServer(t *testing.T) {
	t.Parallel()
	public, root := newRootKey(t)
	pins := memoryPins{}
	api, address := newTestRestoreAPI(t, root, public, pins)

	id, err := api.GetRestoreID(t.Context())

	if err != nil || id != nil {
		t.Fatalf("GetRestoreID = %x, %v, want no restore yet", id, err)
	}
	if stored := pins["serial:"+address]; len(stored) != 8 || binary.BigEndian.Uint64(stored) != 7 {
		t.Errorf("stored serial = %x, want 7", stored)
	}
}

package cloud

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

// memoryPins keeps the pins of the device in memory.
type memoryPins map[string][]byte

func (p memoryPins) ReadPin(_ context.Context, name string) ([]byte, error) { return p[name], nil }

func (p memoryPins) WritePin(_ context.Context, name string, value []byte) error {
	p[name] = value
	return nil
}

func TestRestoreAPI_KeepsTheSerialOfTheCertificateOfTheServer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	rootPublic, root, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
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
	pins := memoryPins{}
	api := NewRestoreAPI(Config{
		Address: served.URL, HTTP: served.Client(), Token: func() string { return "session-token" }, Roots: Roots{rootPublic},
		Now: func() time.Time { return now }, Serials: NewSerials(pins, served.URL),
	})

	id, err := api.GetRestoreID(t.Context())

	if err != nil || id != nil {
		t.Fatalf("GetRestoreID = %x, %v, want no restore yet", id, err)
	}
	if stored := pins["serial:"+served.URL]; len(stored) != 8 || binary.BigEndian.Uint64(stored) != 7 {
		t.Errorf("stored serial = %x, want 7", stored)
	}
}

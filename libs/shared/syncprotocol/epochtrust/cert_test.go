package epochtrust_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

func getNow() time.Time { return time.Unix(1_800_000_000, 0) }

func newKey(tb testing.TB, seed byte) (ed25519.PrivateKey, ed25519.PublicKey) {
	tb.Helper()
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
	public, ok := private.Public().(ed25519.PublicKey)
	if !ok {
		tb.Fatal("not an Ed25519 key")
	}
	return private, public
}

func newCert(tb testing.TB, serial uint64, notBefore, notAfter time.Time) (epochtrust.Cert, ed25519.PublicKey, ed25519.PrivateKey) {
	tb.Helper()
	root, rootPublic := newKey(tb, 1)
	epochPrivate, epochPublic := newKey(tb, 2)
	cert, err := epochtrust.SignCert(root, epochPublic, serial, notBefore, notAfter)
	if err != nil {
		tb.Fatal(err)
	}
	return cert, rootPublic, epochPrivate
}

func TestVerifyCert_AcceptsACertificateOfTheRootInsideItsValidity(t *testing.T) {
	t.Parallel()
	cert, root, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))

	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, cert, getNow()); err != nil {
		t.Errorf("VerifyCert = %v, want nil", err)
	}
}

func TestVerifyCert_RefusesACertificateOutsideItsValidity(t *testing.T) {
	t.Parallel()
	cert, root, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))
	for name, at := range map[string]time.Time{"before": getNow().Add(-2 * time.Hour), "at the end": getNow().Add(time.Hour), "after": getNow().Add(2 * time.Hour)} {
		if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, cert, at); !errors.Is(err, epochtrust.ErrUntrusted) {
			t.Errorf("%s: VerifyCert = %v, want ErrUntrusted", name, err)
		}
	}
}

func TestVerifyCert_RefusesACertificateOfAnotherRootAndAnEmptyRootList(t *testing.T) {
	t.Parallel()
	cert, _, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))
	_, other := newKey(t, 9)

	if err := epochtrust.VerifyCert([]ed25519.PublicKey{other}, cert, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("another root: VerifyCert = %v, want ErrUntrusted", err)
	}
	if err := epochtrust.VerifyCert(nil, cert, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("no roots: VerifyCert = %v, want ErrUntrusted", err)
	}
}

func TestVerifyCert_RefusesACertificateWhoseFieldWasChanged(t *testing.T) {
	t.Parallel()
	cert, root, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))
	cert.NotAfter += 3600

	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, cert, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("VerifyCert = %v, want ErrUntrusted", err)
	}
}

func TestSignCert_RefusesSerialZeroAndAnEmptyValidity(t *testing.T) {
	t.Parallel()
	root, _ := newKey(t, 1)
	_, epoch := newKey(t, 2)

	if _, err := epochtrust.SignCert(root, epoch, 0, getNow(), getNow().Add(time.Hour)); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("serial 0: SignCert = %v, want ErrUntrusted", err)
	}
	if _, err := epochtrust.SignCert(root, epoch, 1, getNow(), getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("empty validity: SignCert = %v, want ErrUntrusted", err)
	}
}

func TestVerifyCert_KeepsTheSerialInTheSignature(t *testing.T) {
	t.Parallel()
	cert, root, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))
	cert.Serial = 2

	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, cert, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("VerifyCert = %v, want ErrUntrusted", err)
	}
}

func newAnnouncement(private ed25519.PrivateKey) *syncv1.RestoreEpoch {
	id := bytes.Repeat([]byte{0x31}, 16)
	return &syncv1.RestoreEpoch{Id: id, IssuedAt: getNow().Unix(), Signature: ed25519.Sign(private, syncprotocol.GetRestoreEpochMessage(id, getNow().Unix()))}
}

func TestVerifyAnnouncement_AcceptsTheAnnouncementOfTheCertifiedKey(t *testing.T) {
	t.Parallel()
	cert, _, private := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))

	if err := epochtrust.VerifyAnnouncement(cert, newAnnouncement(private)); err != nil {
		t.Errorf("VerifyAnnouncement = %v, want nil", err)
	}
}

func TestVerifyAnnouncement_RefusesTheAnnouncementOfAnotherKey(t *testing.T) {
	t.Parallel()
	cert, _, _ := newCert(t, 1, getNow().Add(-time.Hour), getNow().Add(time.Hour))
	other, _ := newKey(t, 9)

	if err := epochtrust.VerifyAnnouncement(cert, newAnnouncement(other)); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("VerifyAnnouncement = %v, want ErrUntrusted", err)
	}
	if err := epochtrust.VerifyAnnouncement(cert, nil); !errors.Is(err, epochtrust.ErrUntrusted) || !errors.Is(err, syncprotocol.ErrInvalidRestoreEpoch) {
		t.Errorf("no announcement: VerifyAnnouncement = %v, want ErrUntrusted wrapping ErrInvalidRestoreEpoch", err)
	}
}

func TestGetCertMessage_EncodesLabelNullByteKeySerialAndValidity(t *testing.T) {
	t.Parallel()
	_, epochPublic := newKey(t, 3)
	cert := epochtrust.Cert{
		EpochKey:  epochPublic,
		Serial:    42,
		NotBefore: 1_700_000_000,
		NotAfter:  1_700_003_600,
	}

	got := epochtrust.GetCertMessage(cert)

	want := append([]byte("numen-sync/epoch-cert/v1"), 0)
	want = append(want, epochPublic...)
	want = binary.BigEndian.AppendUint64(want, 42)
	want = binary.BigEndian.AppendUint64(want, uint64(1_700_000_000))
	want = binary.BigEndian.AppendUint64(want, uint64(1_700_003_600))
	if !bytes.Equal(got, want) {
		t.Errorf("GetCertMessage = %x, want %x", got, want)
	}
}

func TestSignCert_RefusesWrongKeySizes(t *testing.T) {
	t.Parallel()
	root, _ := newKey(t, 1)
	_, epoch := newKey(t, 2)

	if _, err := epochtrust.SignCert(root[:10], epoch, 1, getNow(), getNow().Add(time.Hour)); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("short root: SignCert = %v, want ErrUntrusted", err)
	}
	if _, err := epochtrust.SignCert(root, epoch[:10], 1, getNow(), getNow().Add(time.Hour)); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("short epoch key: SignCert = %v, want ErrUntrusted", err)
	}
}

func TestVerifyCert_ChecksSizesShapeBoundaryAndSkipsShortRoots(t *testing.T) {
	t.Parallel()
	notBefore := getNow().Add(-time.Hour)
	notAfter := getNow().Add(time.Hour)
	cert, root, _ := newCert(t, 1, notBefore, notAfter)

	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, cert, notBefore); err != nil {
		t.Errorf("at NotBefore: VerifyCert = %v, want nil", err)
	}
	if err := epochtrust.VerifyCert([]ed25519.PublicKey{[]byte("short"), root}, cert, getNow()); err != nil {
		t.Errorf("with short root first: VerifyCert = %v, want nil", err)
	}

	badKey := cert
	badKey.EpochKey = cert.EpochKey[:10]
	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, badKey, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("short epoch key: VerifyCert = %v, want ErrUntrusted", err)
	}

	badSig := cert
	badSig.RootSignature = cert.RootSignature[:10]
	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, badSig, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("short signature: VerifyCert = %v, want ErrUntrusted", err)
	}

	zeroSerial := cert
	zeroSerial.Serial = 0
	if err := epochtrust.VerifyCert([]ed25519.PublicKey{root}, zeroSerial, getNow()); !errors.Is(err, epochtrust.ErrUntrusted) || !strings.Contains(err.Error(), "serial is 0") {
		t.Errorf("serial 0: VerifyCert = %v, want ErrUntrusted naming serial 0", err)
	}
}

type stubSerials struct {
	serial         uint64
	readSerialErr  error
	writeSerialErr error
	wroteSerial    bool
	writtenSerial  uint64

	issuedAt         int64
	readIssuedAtErr  error
	writeIssuedAtErr error
	wroteIssuedAt    bool
	writtenIssuedAt  int64
}

func (s *stubSerials) ReadSerial(context.Context) (uint64, error) {
	return s.serial, s.readSerialErr
}

func (s *stubSerials) WriteSerial(_ context.Context, serial uint64) error {
	s.wroteSerial = true
	s.writtenSerial = serial
	return s.writeSerialErr
}

func (s *stubSerials) ReadIssuedAt(context.Context) (int64, error) {
	return s.issuedAt, s.readIssuedAtErr
}

func (s *stubSerials) WriteIssuedAt(_ context.Context, issuedAt int64) error {
	s.wroteIssuedAt = true
	s.writtenIssuedAt = issuedAt
	return s.writeIssuedAtErr
}

func TestCheckSerial_EnforcesMonotonicityAndPropagatesStorageErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	readErr := errors.New("disk read failed")
	if err := epochtrust.CheckSerial(ctx, &stubSerials{readSerialErr: readErr}, epochtrust.Cert{Serial: 5}); !errors.Is(err, readErr) {
		t.Errorf("read error = %v, want %v", err, readErr)
	}

	lower := &stubSerials{serial: 5}
	if err := epochtrust.CheckSerial(ctx, lower, epochtrust.Cert{Serial: 4}); !errors.Is(err, epochtrust.ErrUntrusted) || lower.wroteSerial {
		t.Errorf("lower serial: err=%v wrote=%v, want ErrUntrusted and no write", err, lower.wroteSerial)
	}

	equal := &stubSerials{serial: 5, writeSerialErr: errors.New("must not write")}
	if err := epochtrust.CheckSerial(ctx, equal, epochtrust.Cert{Serial: 5}); err != nil || equal.wroteSerial {
		t.Errorf("equal serial: err=%v wrote=%v, want nil and no write", err, equal.wroteSerial)
	}

	higher := &stubSerials{serial: 5}
	if err := epochtrust.CheckSerial(ctx, higher, epochtrust.Cert{Serial: 6}); err != nil || !higher.wroteSerial || higher.writtenSerial != 6 {
		t.Errorf("higher serial: err=%v wrote=%v val=%d, want nil and 6", err, higher.wroteSerial, higher.writtenSerial)
	}

	writeErr := errors.New("disk write failed")
	if err := epochtrust.CheckSerial(ctx, &stubSerials{serial: 5, writeSerialErr: writeErr}, epochtrust.Cert{Serial: 6}); !errors.Is(err, writeErr) {
		t.Errorf("write error = %v, want %v", err, writeErr)
	}
}

func TestCheckIssuedAt_EnforcesMonotonicityAndPropagatesStorageErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	readErr := errors.New("disk read failed")
	if err := epochtrust.CheckIssuedAt(ctx, &stubSerials{readIssuedAtErr: readErr}, &syncv1.RestoreEpoch{IssuedAt: 100}); !errors.Is(err, readErr) {
		t.Errorf("read error = %v, want %v", err, readErr)
	}

	earlier := &stubSerials{issuedAt: 100}
	if err := epochtrust.CheckIssuedAt(ctx, earlier, &syncv1.RestoreEpoch{IssuedAt: 99}); !errors.Is(err, epochtrust.ErrUntrusted) || earlier.wroteIssuedAt {
		t.Errorf("earlier issued_at: err=%v wrote=%v, want ErrUntrusted and no write", err, earlier.wroteIssuedAt)
	}

	equal := &stubSerials{issuedAt: 100, writeIssuedAtErr: errors.New("must not write")}
	if err := epochtrust.CheckIssuedAt(ctx, equal, &syncv1.RestoreEpoch{IssuedAt: 100}); err != nil || equal.wroteIssuedAt {
		t.Errorf("equal issued_at: err=%v wrote=%v, want nil and no write", err, equal.wroteIssuedAt)
	}

	later := &stubSerials{issuedAt: 100}
	if err := epochtrust.CheckIssuedAt(ctx, later, &syncv1.RestoreEpoch{IssuedAt: 101}); err != nil || !later.wroteIssuedAt || later.writtenIssuedAt != 101 {
		t.Errorf("later issued_at: err=%v wrote=%v val=%d, want nil and 101", err, later.wroteIssuedAt, later.writtenIssuedAt)
	}

	writeErr := errors.New("disk write failed")
	if err := epochtrust.CheckIssuedAt(ctx, &stubSerials{issuedAt: 100, writeIssuedAtErr: writeErr}, &syncv1.RestoreEpoch{IssuedAt: 101}); !errors.Is(err, writeErr) {
		t.Errorf("write error = %v, want %v", err, writeErr)
	}
}

func TestGetRoots_ReturnsTheEmbeddedRootForTheDefaultServer(t *testing.T) {
	t.Parallel()
	want, err := hex.DecodeString(epochtrust.EmbeddedRootHex)
	if err != nil || len(want) != ed25519.PublicKeySize {
		t.Fatalf("EmbeddedRootHex decodes to %d bytes, error %v, want 32", len(want), err)
	}

	roots, err := epochtrust.GetRoots("https://sync.numen.md", "")

	if err != nil || len(roots) != 1 || !bytes.Equal(roots[0], want) {
		t.Errorf("GetRoots = %x %v, want the embedded root", roots, err)
	}
}

func TestGetRoots_HasNoRootForAnotherServerWithoutASetting(t *testing.T) {
	t.Parallel()

	roots, err := epochtrust.GetRoots("http://127.0.0.1:8080", "")

	if err != nil || len(roots) != 0 {
		t.Errorf("GetRoots = %x %v, want none", roots, err)
	}
}

func TestGetRoots_AddsTheRootOfTheSettingForALoopbackServer(t *testing.T) {
	t.Parallel()
	_, public := newKey(t, 5)

	roots, err := epochtrust.GetRoots("http://127.0.0.1:8080", hexOf(public))

	if err != nil || len(roots) != 1 || !bytes.Equal(roots[0], public) {
		t.Errorf("GetRoots = %x %v, want the key of the setting", roots, err)
	}
}

func TestGetRoots_NeverAddsTheRootOfTheSettingForTheDefaultServer(t *testing.T) {
	t.Parallel()
	_, public := newKey(t, 5)

	for _, address := range []string{epochtrust.DefaultServer, epochtrust.DefaultServer + "/"} {
		roots, err := epochtrust.GetRoots(address, hexOf(public))
		if err != nil || len(roots) != 1 || hexOf(roots[0]) != epochtrust.EmbeddedRootHex {
			t.Errorf("%s: GetRoots = %x %v, want only the embedded root", address, roots, err)
		}
	}
}

func TestGetRoots_RefusesARootThatIsNotThirtyTwoBytesOfHex(t *testing.T) {
	t.Parallel()

	roots, err := epochtrust.GetRoots("http://127.0.0.1:8080", "abcd")

	if err == nil || len(roots) != 0 {
		t.Errorf("GetRoots = %x %v, want an error and no root", roots, err)
	}
}

func hexOf(key []byte) string { return hex.EncodeToString(key) }

func TestGetRoots_IgnoresTheRootOfTheSettingForEverySpellingOfTheDefaultServer(t *testing.T) {
	t.Parallel()
	_, public := newKey(t, 7)
	for _, address := range []string{
		"https://sync.numen.md",
		"https://sync.numen.md/",
		"https://sync.numen.md:443",
		"https://sync.numen.md.",
		"HTTPS://SYNC.NUMEN.MD/",
		"https://sync.numen.md/some/path",
	} {
		roots, err := epochtrust.GetRoots(address, hexOf(public))
		if err != nil || len(roots) != 1 || hexOf(roots[0]) != epochtrust.EmbeddedRootHex {
			t.Errorf("GetRoots(%q) = %x %v, want only the embedded root", address, roots, err)
		}
	}
}

func TestGetRoots_ReturnsOnlyTheRootOfTheSettingForAnotherServer(t *testing.T) {
	t.Parallel()
	_, public := newKey(t, 7)
	for _, address := range []string{"https://sync.example.com", "https://sync.numen.md:8443", "http://sync.numen.md", "https://evilsync.numen.md"} {
		roots, err := epochtrust.GetRoots(address, hexOf(public))
		if err != nil || len(roots) != 1 || !bytes.Equal(roots[0], public) {
			t.Errorf("GetRoots(%q) = %x %v, want the key of the setting", address, roots, err)
		}
	}
}

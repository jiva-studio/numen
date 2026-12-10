package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func testNow() time.Time { return time.Unix(1_800_000_000, 0) }

func runTool(tb testing.TB, now func() time.Time, args ...string) (string, error) {
	tb.Helper()
	var out bytes.Buffer
	err := run(args, &out, now)
	return strings.TrimSpace(out.String()), err
}

func newEpochKeyHex(tb testing.TB) string {
	tb.Helper()
	public, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		tb.Fatal(err)
	}
	return hex.EncodeToString(public)
}

func TestKeygen_WritesThePrivateKeyWithModeZeroSixHundredAndPrintsThePublicKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "root.key")

	public, err := runTool(t, testNow, "keygen", "-out", path)

	if err != nil || len(public) != 64 {
		t.Fatalf("keygen = %q %v, want 64 hex digits", public, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file = %v %v, want mode 0600", info, err)
	}
	if _, err := runTool(t, testNow, "keygen", "-out", path); !errors.Is(err, os.ErrExist) {
		t.Errorf("second keygen err = %v, want os.ErrExist", err)
	}
}

func TestSignCert_ProducesACertificateThatVerifyCertAcceptsUntilItExpires(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rootPath := filepath.Join(dir, "root.key")
	public, err := runTool(t, testNow, "keygen", "-out", rootPath)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", newEpochKeyHex(t), "-serial", "1", "-days", "30")
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "cert.json")
	if err := os.WriteFile(certPath, []byte(cert), 0o600); err != nil {
		t.Fatal(err)
	}

	gotOut, err := runTool(t, testNow, "verify-cert", "-root-public", public, "-cert", certPath)
	if err != nil {
		t.Errorf("verify-cert = %v, want ok", err)
	}
	wantUntil := testNow().AddDate(0, 0, 30).UTC().Format(time.RFC3339)
	wantOut := "ok: serial 1, valid until " + wantUntil
	if gotOut != wantOut {
		t.Errorf("verify-cert output = %q, want %q", gotOut, wantOut)
	}
	later := func() time.Time { return testNow().AddDate(0, 0, 31) }
	if _, err := runTool(t, later, "verify-cert", "-root-public", public, "-cert", certPath); err == nil {
		t.Error("verify-cert accepted a certificate after its end")
	}
	other, err := runTool(t, testNow, "keygen", "-out", filepath.Join(dir, "other.key"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", other, "-cert", certPath); err == nil {
		t.Error("verify-cert accepted a certificate of another root")
	}
}

func TestSignCert_RefusesSerialZeroAndAShortEpochKey(t *testing.T) {
	t.Parallel()
	rootPath := filepath.Join(t.TempDir(), "root.key")
	if _, err := runTool(t, testNow, "keygen", "-out", rootPath); err != nil {
		t.Fatal(err)
	}

	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", newEpochKeyHex(t), "-serial", "0", "-days", "30"); err == nil {
		t.Error("sign-cert accepted serial 0")
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", "abcd", "-serial", "1", "-days", "30"); err == nil || !strings.Contains(err.Error(), "-epoch-key") {
		t.Errorf("sign-cert short epoch key err = %v, want -epoch-key error", err)
	}
}

func TestRun_DispatchesAndValidatesArguments(t *testing.T) {
	t.Parallel()

	if _, err := runTool(t, testNow); err == nil {
		t.Error("run with no args succeeded, want usage error")
	}
	if _, err := runTool(t, testNow, "bogus", "extra"); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("run with unknown command err = %v, want error naming bogus", err)
	}
	if (systemClock{}).Now().IsZero() {
		t.Error("systemClock.Now returned zero time")
	}
}

func TestKeygen_ValidatesFlagsAndWriteErrors(t *testing.T) {
	t.Parallel()

	if _, err := runTool(t, testNow, "keygen"); err == nil || !strings.Contains(err.Error(), "keygen needs -out") {
		t.Errorf("keygen without -out err = %v, want keygen needs -out", err)
	}
	if _, err := runTool(t, testNow, "keygen", "-unknown"); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("keygen with unknown flag err = %v, want -unknown error", err)
	}
	wantErr := errors.New("broken pipe")
	path := filepath.Join(t.TempDir(), "root.key")
	if err := run([]string{"keygen", "-out", path}, errWriter{err: wantErr}, testNow); !errors.Is(err, wantErr) {
		t.Errorf("keygen with failing writer = %v, want %v", err, wantErr)
	}
}

func TestReadRootKey_ValidatesFileAndHexLength(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if _, err := readRootKey(filepath.Join(dir, "missing.key")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("readRootKey missing err = %v, want os.ErrNotExist", err)
	}
	shortRoot := filepath.Join(dir, "short.key")
	if err := os.WriteFile(shortRoot, []byte("abcd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRootKey(shortRoot); err == nil || !strings.Contains(err.Error(), "32 bytes") {
		t.Errorf("readRootKey short err = %v, want 32 bytes error", err)
	}
}

func TestSignCert_ValidatesFlagsRootKeyEpochKeyAndDays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rootPath := filepath.Join(dir, "root.key")
	if _, err := runTool(t, testNow, "keygen", "-out", rootPath); err != nil {
		t.Fatal(err)
	}
	epoch := newEpochKeyHex(t)

	if _, err := runTool(t, testNow, "sign-cert", "-unknown"); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("sign-cert with unknown flag err = %v, want -unknown error", err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", filepath.Join(dir, "missing.key"), "-epoch-key", epoch, "-serial", "1", "-days", "1"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sign-cert with missing root key err = %v, want os.ErrNotExist", err)
	}

	shortRoot := filepath.Join(dir, "short.key")
	if err := os.WriteFile(shortRoot, []byte("abcd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", shortRoot, "-epoch-key", epoch, "-serial", "1", "-days", "1"); err == nil || !strings.Contains(err.Error(), "32 bytes") {
		t.Errorf("sign-cert with short root key err = %v, want 32 bytes error", err)
	}

	trailingBadRoot := filepath.Join(dir, "badhex.key")
	if err := os.WriteFile(trailingBadRoot, []byte(epoch+"zz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", trailingBadRoot, "-epoch-key", epoch, "-serial", "1", "-days", "1"); err == nil || !strings.Contains(err.Error(), "32 bytes") {
		t.Errorf("sign-cert with 32-byte-prefix invalid hex root key err = %v, want 32 bytes error", err)
	}

	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch+"zz", "-serial", "1", "-days", "1"); err == nil || !strings.Contains(err.Error(), "-epoch-key") {
		t.Errorf("sign-cert with 32-byte-prefix invalid hex epoch key err = %v, want -epoch-key error", err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch, "-days", "1"); err == nil {
		t.Error("sign-cert without -serial succeeded, want serial 0 rejected")
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch, "-serial", "1"); err == nil || !strings.Contains(err.Error(), "-days must be positive") {
		t.Errorf("sign-cert without -days err = %v, want -days must be positive", err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch, "-serial", "1", "-days", "0"); err == nil || !strings.Contains(err.Error(), "-days must be positive") {
		t.Errorf("sign-cert with -days 0 err = %v, want -days must be positive", err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch, "-serial", "1", "-days", "-1"); err == nil || !strings.Contains(err.Error(), "-days must be positive") {
		t.Errorf("sign-cert with -days -1 err = %v, want -days must be positive", err)
	}
	if _, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", epoch, "-serial", "1", "-days", "1"); err != nil {
		t.Errorf("sign-cert with -days 1 = %v, want ok", err)
	}
}

func TestVerifyCert_ValidatesInputsAndOutputErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rootPath := filepath.Join(dir, "root.key")
	public, err := runTool(t, testNow, "keygen", "-out", rootPath)
	if err != nil {
		t.Fatal(err)
	}
	certJSON, err := runTool(t, testNow, "sign-cert", "-root", rootPath, "-epoch-key", newEpochKeyHex(t), "-serial", "1", "-days", "1")
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "cert.json")
	if err := os.WriteFile(certPath, []byte(certJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := runTool(t, testNow, "verify-cert", "-unknown"); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("verify-cert with unknown flag err = %v, want -unknown error", err)
	}
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", "abcd", "-cert", certPath); err == nil || !strings.Contains(err.Error(), "-root-public") {
		t.Errorf("verify-cert short root-public err = %v, want -root-public error", err)
	}
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", public+"zz", "-cert", certPath); err == nil || !strings.Contains(err.Error(), "-root-public") {
		t.Errorf("verify-cert bad hex root-public err = %v, want -root-public error", err)
	}
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", public, "-cert", filepath.Join(dir, "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("verify-cert with missing cert file err = %v, want os.ErrNotExist", err)
	}

	badJSONPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSONPath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var syntaxErr *json.SyntaxError
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", public, "-cert", badJSONPath); !errors.As(err, &syntaxErr) {
		t.Errorf("verify-cert with malformed JSON err = %v, want *json.SyntaxError", err)
	}

	var cf certFile
	if err := json.Unmarshal([]byte(certJSON), &cf); err != nil {
		t.Fatal(err)
	}
	cf.RootSignature = "zzzz"
	badHexBytes, err := json.Marshal(cf)
	if err != nil {
		t.Fatal(err)
	}
	badHexPath := filepath.Join(dir, "badhex.json")
	if err := os.WriteFile(badHexPath, badHexBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	var hexErr hex.InvalidByteError
	if _, err := runTool(t, testNow, "verify-cert", "-root-public", public, "-cert", badHexPath); !errors.As(err, &hexErr) {
		t.Errorf("verify-cert with non-hex signature err = %v, want hex.InvalidByteError", err)
	}

	wantErr := errors.New("write failed")
	if err := run([]string{"verify-cert", "-root-public", public, "-cert", certPath}, errWriter{err: wantErr}, testNow); !errors.Is(err, wantErr) {
		t.Errorf("verify-cert with failing writer = %v, want %v", err, wantErr)
	}
}

func TestMain_ExecutesKeygen(t *testing.T) {
	origArgs := os.Args
	origStdout := os.Stdout
	defer func() {
		os.Args = origArgs
		os.Stdout = origStdout
	}()

	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := devNull.Close(); err != nil {
			t.Error(err)
		}
	}()

	keyPath := filepath.Join(t.TempDir(), "main.key")
	os.Args = []string{"epochkey", "keygen", "-out", keyPath}
	os.Stdout = devNull

	main()

	if _, err := os.Stat(keyPath); err != nil {
		t.Errorf("main did not write key file: %v", err)
	}
}

func TestMain_ExitsWithErrorWhenArgsMissing(t *testing.T) {
	if os.Getenv("EPOCHKEY_MAIN_ERROR_HELPER") == "1" {
		os.Args = []string{"epochkey"}
		main()
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMain_ExitsWithErrorWhenArgsMissing$")
	cmd.Env = append(os.Environ(), "EPOCHKEY_MAIN_ERROR_HELPER=1")
	output, err := cmd.CombinedOutput()
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("main() exit = %v (output=%q), want exit code 1", err, string(output))
	}
	if !strings.Contains(string(output), "epochkey:") {
		t.Errorf("output = %q, want epochkey: prefix", string(output))
	}
}

func TestKeygen_ReturnsErrorWhenRandFails(t *testing.T) {
	origReader := rand.Reader
	t.Cleanup(func() { rand.Reader = origReader })
	wantErr := errors.New("entropy unavailable")
	rand.Reader = errReader{err: wantErr}

	path := filepath.Join(t.TempDir(), "root.key")
	if _, err := runTool(t, testNow, "keygen", "-out", path); !errors.Is(err, wantErr) {
		t.Errorf("keygen with failing rand = %v, want %v", err, wantErr)
	}
}

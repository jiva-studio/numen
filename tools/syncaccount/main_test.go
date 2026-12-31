package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestCommandsStopWhenKeyDerivationFails(t *testing.T) {
	if os.Getenv("GODEBUG") != "fips140=only" {
		command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCommandsStopWhenKeyDerivationFails$")
		command.Env = append(os.Environ(), "GODEBUG=fips140=only")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("key derivation failure: %v\n%s", err, output)
		}
		return
	}
	words, err := identity.NewRecoveryWords(newLabelStream("test words"))
	if err != nil {
		t.Fatal(err)
	}
	_, want := words.DeriveRecoveryKey()
	if want == nil {
		t.Fatal("the restricted runtime accepted the key")
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("the command tried to contact the account server after key derivation failed")
		return nil, errors.New("unexpected request")
	})
	const server = "https://account.test"
	for _, args := range [][]string{
		{"seed", "-label", "test", "-sign-in-server", server, "-out", t.TempDir()},
		{"list-devices", "-sign-in-server", server, "-words", strings.Join(words.List(), " ")},
	} {
		if err := run(t.Context(), args, io.Discard); err == nil || err.Error() != want.Error() {
			t.Errorf("%s: %v, want %v", args[0], err, want)
		}
	}
}

type failingEntropy struct {
	source io.Reader
	reads  int
	err    error
}

func (r *failingEntropy) Read(p []byte) (int, error) {
	// The runtime can make a separate one-byte read before asking for a key.
	if len(p) > 1 {
		if r.reads == 0 {
			return 0, r.err
		}
		r.reads--
	}
	return r.source.Read(p)
}

func TestMakeIdentityReportsChainAndDeviceErrors(t *testing.T) {
	t.Setenv("GODEBUG", "cryptocustomrand=1")
	original := rand.Reader
	t.Cleanup(func() { rand.Reader = original })
	failure := errors.New("entropy unavailable")
	for _, reads := range []int{0, 1} {
		rand.Reader = &failingEntropy{source: original, reads: reads, err: failure}
		if _, err := makeIdentity("test", newClock().Now()); !errors.Is(err, failure) {
			t.Errorf("failure after %d successful key reads: %v, want %v", reads, err, failure)
		}
	}
}

func TestMakeIdentity_MakesTheSameWordsForTheSameLabel(t *testing.T) {
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	one, err := makeIdentity("a scenario 1", now)
	if err != nil {
		t.Fatal(err)
	}
	again, err := makeIdentity("a scenario 1", now)
	if err != nil {
		t.Fatal(err)
	}
	other, err := makeIdentity("a scenario 2", now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(one.words.List(), again.words.List()) || one.chain.Root().Fingerprint() != again.chain.Root().Fingerprint() {
		t.Error("the same label made another account")
	}
	if slices.Equal(one.words.List(), other.words.List()) {
		t.Error("two labels made the same words")
	}
}

func TestMakeIdentity_ListsTheComputersInTheChain(t *testing.T) {
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	made, err := makeIdentity("a scenario", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := made.first.Len(); got != 2 {
		t.Errorf("the chain of the first sign-in has %d entries, want 2", got)
	}
	if got := len(made.chain.GetRoster().ListActive()); got != len(getComputerNames()) {
		t.Errorf("the chain lists %d devices, want %d", got, len(getComputerNames()))
	}
	if err := made.chain.VerifyAt(now); err != nil {
		t.Errorf("the chain does not verify at the time of its making: %v", err)
	}
	if !made.chain.IsExtensionOf(made.first) {
		t.Error("the full chain does not extend the chain of the first sign-in")
	}
}

func TestBuildSeedFile_OpensTheKeysOfEveryComputerForItsDevice(t *testing.T) {
	made, err := makeIdentity("a scenario", newClock().Now())
	if err != nil {
		t.Fatal(err)
	}
	file, err := buildSeedFile(made)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.ParseChain(file.Chain)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range getComputerNames() {
		raw, err := base64.RawURLEncoding.DecodeString(file.Computers[name].Credentials[keyName])
		if err != nil {
			t.Fatal(err)
		}
		record, err := identity.ParseRecord(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := identity.NewState(record, chain); err != nil {
			t.Errorf("%s: its keys do not open for the chain: %v", name, err)
		}
	}
	delete(made.devices, "third")
	if _, err := buildSeedFile(made); err == nil {
		t.Error("buildSeedFile accepted a missing device key")
	}
}

func TestEncodeQuery_SortsKeysAndEscapesSpaces(t *testing.T) {
	got := encodeQuery(url.Values{"b": {"x y"}, "a": {"1"}})
	if want := "a=1&b=x%20y"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func writeText(t *testing.T, w http.ResponseWriter, text string) {
	t.Helper()
	if _, err := w.Write([]byte(text)); err != nil {
		t.Error(err)
	}
}

func TestFindText_FailsOnAnObjectWithTheText(t *testing.T) {
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list-type") == "2" {
			writeText(t, w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>one</Key><LastModified>2026-11-26T12:00:00Z</LastModified></Contents></ListBucketResult>`)
			return
		}
		writeText(t, w, "sealed bytes with milk inside")
	}))
	defer served.Close()
	b := bucket{endpoint: served.URL, name: "numen-sync", region: "us-east-1", access: "a", secret: "s", client: served.Client()}
	if _, err := b.findText(t.Context(), []byte("milk"), time.Unix(0, 0)); err == nil {
		t.Error("a text in an object was not found")
	}
	if read, err := b.findText(t.Context(), []byte("bread"), time.Unix(0, 0)); err != nil || read != 1 {
		t.Errorf("read %d objects, error %v; want 1 and no error", read, err)
	}
	if _, err := b.findText(t.Context(), []byte("bread"), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Error("a bucket with no object since then passed")
	}
}

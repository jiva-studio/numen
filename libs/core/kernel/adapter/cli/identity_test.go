package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/identityfile"
	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

// keyStore is the key store of the machine, kept in memory.
type keyStore struct {
	mu   sync.Mutex
	keys map[string]string
}

func (s *keyStore) GetKey(_ context.Context, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value, ok := s.keys[name]; ok {
		return value, nil
	}
	return "", plugin.ErrNoKey
}

func (s *keyStore) SetKey(_ context.Context, name, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[name] = key
	return nil
}

func (s *keyStore) DeleteKey(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.keys[name]; !ok {
		return plugin.ErrNoKey
	}
	delete(s.keys, name)
	return nil
}

type deviceName struct{}

func (deviceName) GetInstanceName() string { return "Build server" }

// device is one installation: its keys and chain file, read by the identity use cases the container builds.
type device struct {
	keys  *keyStore
	chain *identityfile.Chain
}

func newDevice(t *testing.T) device {
	t.Helper()
	return device{keys: &keyStore{keys: map[string]string{}}, chain: identityfile.Open(t.TempDir())}
}

func (d device) open() (cli.Identity, error) {
	deps := identity.NewDeps(d.keys, deviceName{}, testsupport.NewClock(), testsupport.GetMachineEntropy()).
		WithProgress(identity.NewProgress()).WithChains(d.chain)
	links := devicelink.NewDeps(identity.NewStoredIdentity(deps), deviceName{}, testsupport.NewClock(), testsupport.GetMachineEntropy(), devicelink.NewLinks())
	return cli.Identity{
		Get:     identity.NewGetIdentity(deps),
		Create:  identity.NewCreateIdentityOfNewWords(deps),
		Restore: identity.NewStartRestore(deps),
		Devices: devicelink.NewListDevices(links),
	}, nil
}

func (d device) run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	session := stubSession{Identity: d.open}
	err := cli.Run(t.Context(), &out, io.Discard, args, func(cli.Locations) cli.Session { return session.session() })
	return out.String(), err
}

func getField(t *testing.T, output, name string) string {
	t.Helper()
	for line := range strings.Lines(output) {
		if rest, ok := strings.CutPrefix(line, name+" "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatalf("no %s in:\n%s", name, output)
	return ""
}

func TestIdentityCreate_PrintsTheWordsAndShowAndDevicesNameThisDevice(t *testing.T) {
	t.Parallel()
	d := newDevice(t)

	created, err := d.run(t, "identity", "create")
	if err != nil {
		t.Fatalf("identity create: %v\n%s", err, created)
	}
	if words := strings.Fields(getField(t, created, "words")); len(words) != 12 {
		t.Fatalf("identity create printed %d words, want 12:\n%s", len(words), created)
	}
	shown, err := d.run(t, "identity", "show")
	if err != nil {
		t.Fatalf("identity show: %v\n%s", err, shown)
	}
	if account := getField(t, created, "account"); account == "" || getField(t, shown, "account") != account {
		t.Errorf("identity show does not name the account identity create made:\n%s\n%s", created, shown)
	}
	devices, err := d.run(t, "identity", "devices")
	if err != nil {
		t.Fatalf("identity devices: %v\n%s", err, devices)
	}
	if device := getField(t, created, "device"); !strings.HasPrefix(devices, device+"  added ") || !strings.Contains(devices, "(this device)") {
		t.Errorf("identity devices does not list this device %q:\n%s", device, devices)
	}
}

func TestIdentityCreate_RefusesASecondIdentity(t *testing.T) {
	t.Parallel()
	d := newDevice(t)
	if out, err := d.run(t, "identity", "create"); err != nil {
		t.Fatalf("identity create: %v\n%s", err, out)
	}
	if _, err := d.run(t, "identity", "create"); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("second identity create: %v; want %v", err, identitydomain.ErrIdentityExists)
	}
}

func TestIdentityShow_RefusesWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	if _, err := newDevice(t).run(t, "identity", "show"); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("identity show: %v; want %v", err, identitydomain.ErrNoIdentity)
	}
}

// The restore reads the words from stdin and keeps the restore in the key store; a plugin of the account completes it.
func TestIdentityRestore_KeepsTheRestoreOfTheWordsReadFromStdin(t *testing.T) {
	s := newSession(t)
	first := newDevice(t)
	created, err := first.run(t, "identity", "create")
	if err != nil {
		t.Fatalf("identity create: %v\n%s", err, created)
	}
	s.types(getField(t, created, "words") + "\n")

	second := newDevice(t)
	if out, err := second.run(t, "identity", "restore"); err != nil {
		t.Fatalf("identity restore: %v\n%s", err, out)
	}
	if _, err := second.keys.GetKey(t.Context(), keyentry.PendingRestore); err != nil {
		t.Errorf("the key store holds no pending restore: %v", err)
	}
}

func TestIdentityRestore_RefusesWordsThatAreNotRecoveryWords(t *testing.T) {
	s := newSession(t)
	s.types("bees make honey\n")
	if _, err := newDevice(t).run(t, "identity", "restore"); !errors.Is(err, identitydomain.ErrInvalidWords) {
		t.Fatalf("identity restore: %v; want %v", err, identitydomain.ErrInvalidWords)
	}
}

func TestIdentity_RefusesOnAnInstallationWithoutKeys(t *testing.T) {
	t.Parallel()
	session := stubSession{Identity: func() (cli.Identity, error) { return cli.Identity{}, cli.ErrNoKeyStore }}
	err := cli.Run(t.Context(), io.Discard, io.Discard, []string{"identity", "show"}, func(cli.Locations) cli.Session { return session.session() })
	if !errors.Is(err, cli.ErrNoKeyStore) {
		t.Fatalf("identity show: %v; want %v", err, cli.ErrNoKeyStore)
	}
}

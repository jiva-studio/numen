// Package ownstacktest drives a second test stack of the real sync server through the control API of the stand, for the tests that roll its database back or
// age its records.
package ownstacktest

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

// Env is the address of the stand control API of a test stack that only the tests of one package use, one test at a time. The tests that roll the database back,
// issue a restore epoch or age the deletion records act on every account of the stack, so they need a stack that no other test shares. stacktest.EnvURL and the
// other variables of the stack must point at that same stack.
const Env = "NUMEN_SYNC_OWN_STACK_URL"

// EnvRequired set to 1 makes a test that needs an own stack fail, not skip, when Env is not set. Only the job step that starts an own stack sets it;
// NUMEN_SYNC_TEST_REQUIRED does not, because the step that runs the shared stack has none.
const EnvRequired = "NUMEN_SYNC_OWN_STACK_REQUIRED"

// callWait bounds one call of the control API; a restore waits for the server to start again.
const callWait = 3 * time.Minute

// Stack drives a test stack through its stand control API: it takes the database apart and puts it back, which the proxy in front of the server cannot do.
type Stack struct {
	URL  string
	Sync *stacktest.Stack
}

// Snapshot is a copy of the database of an own stack, kept by the stand.
type Snapshot struct {
	id string
}

// ShareEntrySize is what the server keeps of one entry of a share log: its kind, the bytes of its owner body and the bytes of all of it that the
// server counts against the caps of the log.
type ShareEntrySize struct {
	Kind      int
	OwnerBody int
	Counted   int
}

// Get returns the own stack named by Env. The database goes back to its state at the call when the test ends, so no test leaves an epoch, an account or a
// pruned record to the next. The test skips when the variable is not set, and fails then when EnvRequired is 1. A test that uses it must not call t.Parallel,
// and the packages that use it run one at a time (go test -p 1).
func Get(t *testing.T) *Stack {
	t.Helper()
	address := strings.TrimSuffix(os.Getenv(Env), "/")
	if address == "" {
		if os.Getenv(EnvRequired) != "1" {
			t.Skip("no own sync stack: set " + Env + " to the stand control API of a stack that no other test uses")
		}
		t.Fatalf("no own sync stack: set %s to the stand control API of a stack that no other test uses, and %s to its server", Env, stacktest.EnvURL)
	}
	o := &Stack{URL: address, Sync: stacktest.GetStack(t)}
	o.checkServes(t)
	baseline := o.CreateSnapshot(t)
	t.Cleanup(func() { o.RollBack(t, baseline) })
	return o
}

// CreateSnapshot copies the database. The copy is deleted when the test ends.
func (o *Stack) CreateSnapshot(t *testing.T) Snapshot {
	t.Helper()
	var answer struct {
		ID string `json:"id"`
	}
	if err := o.call(http.MethodPost, "/snapshots", nil, &answer); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := o.call(http.MethodDelete, "/snapshots/"+answer.ID, nil, nil); err != nil {
			t.Log(err)
		}
	})
	return Snapshot{id: answer.ID}
}

// RollBack stops the server, replaces the database with the snapshot and starts the server again, as the restore of a backup does. Every account goes
// back to the state of the snapshot.
func (o *Stack) RollBack(t *testing.T, snapshot Snapshot) {
	t.Helper()
	if err := o.TryRollBack(snapshot); err != nil {
		t.Fatal(err)
	}
}

// TryRollBack is RollBack for a caller that is not the goroutine of the test, such as a hook of the proxy.
func (o *Stack) TryRollBack(snapshot Snapshot) error {
	return o.call(http.MethodPost, "/snapshots/"+snapshot.id+"/restore", nil, nil)
}

// CreateRestoreEpoch makes the server sign and store a restore epoch, as the operator does after a restore, and returns its id.
func (o *Stack) CreateRestoreEpoch(t *testing.T) []byte {
	t.Helper()
	id, err := o.TryCreateRestoreEpoch()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TryCreateRestoreEpoch is CreateRestoreEpoch for a caller that is not the goroutine of the test, such as a hook of the proxy.
func (o *Stack) TryCreateRestoreEpoch() ([]byte, error) {
	var answer struct {
		ID string `json:"id"`
	}
	if err := o.call(http.MethodPost, "/restore-epochs", nil, &answer); err != nil {
		return nil, err
	}
	return hex.DecodeString(answer.ID)
}

// DeleteAccountData removes the vaults, the catalogs and the usage of every account and keeps the accounts, their device chains and their subscriptions, as the
// retention job of the server does for an account whose paid period ended long ago.
func (o *Stack) DeleteAccountData(t *testing.T) {
	t.Helper()
	if err := o.call(http.MethodPost, "/accounts/data/delete", nil, nil); err != nil {
		t.Fatal(err)
	}
}

// ForgetRemovals ages every deletion record past its life of 90 days and has the server prune them, so that a device that was away has to read the vault
// again from the start.
func (o *Stack) ForgetRemovals(t *testing.T) {
	t.Helper()
	if err := o.TryForgetRemovals(); err != nil {
		t.Fatal(err)
	}
}

// TryForgetRemovals is ForgetRemovals for a caller that is not the goroutine of the test, such as a hook of the proxy.
func (o *Stack) TryForgetRemovals() error {
	return o.call(http.MethodPost, "/removals/forget", map[string]any{}, nil)
}

// EndSubscriptions moves the end of the paid period of every account to the duration ago, so that the server finds each account in the phase that long after
// the end. A negative duration puts the end into the future, as a new purchase does.
func (o *Stack) EndSubscriptions(t *testing.T, ago time.Duration) {
	t.Helper()
	if err := o.call(http.MethodPost, "/entitlements/end", map[string]any{"ago_seconds": int64(ago.Seconds())}, nil); err != nil {
		t.Fatal(err)
	}
}

// ReadShareEntrySizes returns the size of every entry of the share log, in the order of the log.
func (o *Stack) ReadShareEntrySizes(t *testing.T, shareID []byte) []ShareEntrySize {
	t.Helper()
	var entries []struct {
		Kind      int `json:"kind"`
		OwnerBody int `json:"owner_body"`
		Counted   int `json:"counted"`
	}
	if err := o.call(http.MethodGet, "/shares/"+hex.EncodeToString(shareID)+"/entries", nil, &entries); err != nil {
		t.Fatal(err)
	}
	sizes := make([]ShareEntrySize, 0, len(entries))
	for _, entry := range entries {
		sizes = append(sizes, ShareEntrySize{Kind: entry.Kind, OwnerBody: entry.OwnerBody, Counted: entry.Counted})
	}
	return sizes
}

// AddMembers makes count accounts that exist only on the server and makes each an active reader of the share at its epoch, as if the owner had added them, so
// that the share reaches a cap of the server without that many devices. The owner knows none of them.
func (o *Stack) AddMembers(t *testing.T, shareID []byte, count int) {
	t.Helper()
	if err := o.call(http.MethodPost, "/shares/"+hex.EncodeToString(shareID)+"/members", map[string]any{"count": count}, nil); err != nil {
		t.Fatal(err)
	}
}

func (o *Stack) checkServes(t *testing.T) {
	t.Helper()
	var health struct {
		ServerURL string `json:"server_url"`
	}
	if err := o.call(http.MethodGet, "/health", nil, &health); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSuffix(health.ServerURL, "/") != strings.TrimSuffix(o.Sync.URL, "/") {
		t.Fatalf("the stand at %s of %s runs the server %s, not %s of %s: the tests would roll back another stack", o.URL, Env, health.ServerURL, o.Sync.URL, stacktest.EnvURL)
	}
}

func (o *Stack) call(method, path string, body, answer any) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), callWait)
	defer cancel()
	var payload io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, o.URL+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("%s %s of the stand: %w", method, path, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	if response.StatusCode/100 != 2 {
		text, err := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		if err != nil {
			return fmt.Errorf("%s %s of the stand answered %d: read the answer: %w", method, path, response.StatusCode, err)
		}
		return fmt.Errorf("%s %s of the stand answered %d: %s", method, path, response.StatusCode, strings.TrimSpace(string(text)))
	}
	if answer == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(answer); err != nil {
		return fmt.Errorf("%s %s of the stand: read the answer: %w", method, path, err)
	}
	return nil
}

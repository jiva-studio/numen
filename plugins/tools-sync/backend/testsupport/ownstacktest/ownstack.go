// Package ownstacktest drives a second test stack of the real sync server, for the tests that roll its database back or age its records.
package ownstacktest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

// Env names the compose project of a test stack that only the tests of one package use, one test at a time. The tests that roll the database back,
// issue a restore epoch or age the deletion records act on every account of the stack, so they need a stack that no other test shares. synctest.EnvURL and the other
// variables of the stack must point at that same stack.
const Env = "NUMEN_SYNC_OWN_STACK"

// EnvRequired set to 1 makes a test that needs an own stack fail, not skip, when Env is not set. Only the job step that starts an own stack sets it; NUMEN_SYNC_TEST_REQUIRED does not, because
// the step that runs the shared stack has none.
const EnvRequired = "NUMEN_SYNC_OWN_STACK_REQUIRED"

const (
	ownDatabase    = "numen_sync"
	ownPostgres    = "postgres"
	ownOwner       = "numen_sync_owner"
	ownCommandWait = 2 * time.Minute
	ownStartWait   = 90 * time.Second
)

var ownEpochLine = regexp.MustCompile(`restore epoch issued: epoch ([0-9a-f]{32})`)

// Stack drives a test stack through docker compose: it takes the database apart and puts it back, which the proxy in front of the server cannot do.
type Stack struct {
	Project string
	Sync    *synctest.Stack
}

// Snapshot is a dump of the database of an own stack.
type Snapshot struct {
	file string
}

// Get returns the own stack named by Env. The database goes back to its state at the call when the test ends, so no test leaves an epoch, an account or a pruned record to the next. The test skips when the variable is not set, and fails then when EnvRequired is 1. A test that uses
// it must not call t.Parallel, and the packages that use it run one at a time (go test -p 1).
func Get(t *testing.T) *Stack {
	t.Helper()
	project := os.Getenv(Env)
	if project == "" {
		if os.Getenv(EnvRequired) != "1" {
			t.Skip("no own sync stack: set " + Env + " to the compose project of a stack that no other test uses")
		}
		t.Fatalf("no own sync stack: set %s to the compose project of a stack that no other test uses, and %s to its address", Env, synctest.EnvURL)
	}
	o := &Stack{Project: project, Sync: synctest.GetStack(t)}
	o.checkServes(t)
	baseline := o.CreateSnapshot(t)
	t.Cleanup(func() { o.RollBack(t, baseline) })
	return o
}

// CreateSnapshot dumps the database. The dump is deleted when the test ends.
func (o *Stack) CreateSnapshot(t *testing.T) Snapshot {
	t.Helper()
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	snapshot := Snapshot{file: "/tmp/numen-test-" + hex.EncodeToString(id) + ".dump"}
	o.run(t, "", "exec", "-T", ownPostgres, "pg_dump", "-U", ownPostgres, "--format=custom", "--file", snapshot.file, ownDatabase)
	t.Cleanup(func() { o.runQuietly(t, "exec", "-T", ownPostgres, "rm", "-f", snapshot.file) })
	return snapshot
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
	psql := []string{"exec", "-T", ownPostgres, "psql", "-U", ownPostgres, "--set", "ON_ERROR_STOP=1", "--quiet", "--dbname", ownPostgres}
	steps := []struct {
		stdin string
		args  []string
	}{
		{"", []string{"stop", "--timeout", "2", "sync"}},
		{"DROP DATABASE IF EXISTS " + ownDatabase + " WITH (FORCE)", psql},
		{"CREATE DATABASE " + ownDatabase + " OWNER " + ownOwner, psql},
		{"", []string{"exec", "-T", ownPostgres, "pg_restore", "-U", ownPostgres, "--exit-on-error", "--dbname", ownDatabase, snapshot.file}},
		{"", []string{"start", "sync"}},
	}
	for _, step := range steps {
		if _, err := o.runE(step.stdin, step.args...); err != nil {
			return err
		}
	}
	return o.waitHealthy()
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
	out, err := o.runE("", "exec", "-T", "sync", "/numen-sync", "admin", "issue-restore-epoch")
	if err != nil {
		return nil, err
	}
	found := ownEpochLine.FindSubmatch(out)
	if found == nil {
		return nil, fmt.Errorf("issue-restore-epoch printed %q, want a line with the id of the epoch", out)
	}
	return hex.DecodeString(string(found[1]))
}

// DeleteAccountData removes the vaults, the catalogs and the usage of every account and keeps the accounts, their device chains and their subscriptions, as the
// retention job of the server does for an account whose paid period ended long ago.
func (o *Stack) DeleteAccountData(t *testing.T) {
	t.Helper()
	o.runSQL(t, "DELETE FROM vaults; DELETE FROM account_log; UPDATE account_usage SET used_bytes = 0", ownDatabase)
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
	age := "UPDATE files SET committed_at = now() - interval '91 days' WHERE deleted"
	if _, err := o.runE(age, "exec", "-T", ownPostgres, "psql", "-U", ownPostgres, "--set", "ON_ERROR_STOP=1", "--quiet", "--dbname", ownDatabase); err != nil {
		return err
	}
	_, err := o.runE("", "exec", "-T", "sync", "/numen-sync", "admin", "prune-tombstones")
	return err
}

// EndSubscriptions moves the end of the paid period of every account to the duration ago, so that the server finds each account in the phase that long after the end. A negative duration puts the end into the future, as a new purchase does.
func (o *Stack) EndSubscriptions(t *testing.T, ago time.Duration) {
	t.Helper()
	o.runSQL(t, fmt.Sprintf("UPDATE entitlements SET ends_at = now() - interval '%d seconds', period_end = now() - interval '%d seconds'", int(ago.Seconds()), int(ago.Seconds())), ownDatabase)
}

// ShareEntrySize is what the server keeps of one entry of a share log: its kind, the bytes of its owner body and the bytes of all of it that the
// server counts against the caps of the log.
type ShareEntrySize struct {
	Kind      int
	OwnerBody int
	Counted   int
}

// ReadShareEntrySizes returns the size of every entry of the share log, in the order of the log.
func (o *Stack) ReadShareEntrySizes(t *testing.T, shareID []byte) []ShareEntrySize {
	t.Helper()
	query := fmt.Sprintf(`SELECT kind, octet_length(enc_owner_body),
  octet_length(enc_owner_body) + octet_length(enc_share_body) + octet_length(prev_key_seal) + octet_length(key_commitment)
FROM share_log WHERE share_id = '\x%x' ORDER BY version`, shareID)
	out := o.run(t, query, "exec", "-T", ownPostgres, "psql", "-U", ownPostgres, "--set", "ON_ERROR_STOP=1", "--quiet",
		"--tuples-only", "--no-align", "--field-separator= ", "--dbname", ownDatabase)
	var sizes []ShareEntrySize
	for line := range strings.Lines(string(out)) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var size ShareEntrySize
		if _, err := fmt.Sscan(line, &size.Kind, &size.OwnerBody, &size.Counted); err != nil {
			t.Fatalf("a row of share_log reads %q: %v", line, err)
		}
		sizes = append(sizes, size)
	}
	return sizes
}

// AddMembers makes count accounts that exist only in the database and makes each an active reader of the share at its epoch, as if the owner
// had added them, so that the share reaches a cap of the server without that many devices. The owner knows none of them.
func (o *Stack) AddMembers(t *testing.T, shareID []byte, count int) {
	t.Helper()
	salt := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	o.runSQL(t, fmt.Sprintf(`WITH made AS (
  INSERT INTO accounts (id, root_sign_key, created_at)
  SELECT substring(sha256(convert_to('%[1]x account ' || n, 'UTF8')) FROM 1 FOR 16), sha256(convert_to('%[1]x root ' || n, 'UTF8')), now()
  FROM generate_series(1, %[2]d) AS n
  RETURNING id, root_sign_key
)
INSERT INTO share_members (share_id, reader_account_id, reader_root_sign_key, added_version, seal, seal_epoch)
SELECT s.id, made.id, made.root_sign_key, s.head_version, '\x00', s.epoch FROM made, shares AS s WHERE s.id = '\x%[3]x'`, salt, count, shareID), ownDatabase)
}

func (o *Stack) runSQL(t *testing.T, statements, database string) {
	t.Helper()
	o.run(t, statements, "exec", "-T", ownPostgres, "psql", "-U", ownPostgres, "--set", "ON_ERROR_STOP=1", "--quiet", "--dbname", database)
}

func (o *Stack) run(t *testing.T, stdin string, args ...string) []byte {
	t.Helper()
	out, err := o.runE(stdin, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (o *Stack) runE(stdin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ownCommandWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", o.Project}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker compose -p %s %s: %w\n%s", o.Project, strings.Join(args, " "), err, stderr.String())
	}
	return stdout.Bytes(), nil
}

func (o *Stack) runQuietly(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), ownCommandWait)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", o.Project}, args...)...).Run(); err != nil {
		t.Logf("docker compose -p %s %s: %v", o.Project, strings.Join(args, " "), err)
	}
}

func (o *Stack) waitHealthy() error {
	deadline := synctest.GetNow().Add(ownStartWait)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := exec.CommandContext(ctx, "docker", "compose", "-p", o.Project, "exec", "-T", "sync", "/numen-sync", "healthcheck").Run()
		cancel()
		if err == nil {
			return nil
		}
		if synctest.GetNow().After(deadline) {
			return fmt.Errorf("the server of %s is not healthy %s after the start: %w", o.Project, ownStartWait, err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (o *Stack) checkServes(t *testing.T) {
	t.Helper()
	address, err := url.Parse(o.Sync.URL)
	if err != nil {
		t.Fatalf("%s is not an address: %v", synctest.EnvURL, err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatalf("%s has no port: %s", synctest.EnvURL, o.Sync.URL)
	}
	out := o.run(t, "", "ps", "payment", "--format", "json")
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		var container struct {
			Publishers []struct {
				PublishedPort int `json:"PublishedPort"`
			} `json:"Publishers"`
		}
		if json.Unmarshal(line, &container) != nil {
			continue
		}
		for _, publisher := range container.Publishers {
			if publisher.PublishedPort == port {
				return
			}
		}
	}
	t.Fatalf("the project %s of %s does not publish port %d of %s: the tests would roll back another stack", o.Project, Env, port, synctest.EnvURL)
}

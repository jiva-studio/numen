package share

import (
	"bytes"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func addShareOfEpochFixture(t *testing.T, env *shareEnv, readers ...domainshare.Reader) {
	t.Helper()
	addActiveShareFixture(t, env, bytes.Repeat([]byte{0x61}, 16), "Food", [32]byte(bytes.Repeat([]byte{0x62}, 32)), readers, domainshare.PhaseActive)
}

func isShareDue(t *testing.T, env *shareEnv) bool {
	t.Helper()
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want one share", roots, err)
	}
	return roots[0].IsRotationDue()
}

func TestReadShares_FindsAShareDueWhenItsKeyIsOfAnEarlierEpochOfTheAccount(t *testing.T) {
	cases := map[string]struct {
		accountEpoch uint32
		want         bool
	}{
		"the epoch of the key":  {accountEpoch: 0, want: false},
		"a later account epoch": {accountEpoch: 1, want: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			env := newShareEnv(t)
			addShareOfEpochFixture(t, env)
			env.id.id.KeyEpoch = c.accountEpoch

			if got := isShareDue(t, env); got != c.want {
				t.Errorf("due = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRotateDueKey_RotatesAShareWhoseKeyIsOfAnEarlierEpochOfTheAccount(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addShareOfEpochFixture(t, env, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))
	env.id.id.KeyEpoch = 1
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want one share", roots, err)
	}

	isRotated, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, roots[0])

	if err != nil || !isRotated {
		t.Fatalf("rotated = %v, error = %v, want a rotation", isRotated, err)
	}
	if got := listAppendedKinds(env); !slices.Equal(got, []domainshare.LogKind{domainshare.LogRotate}) {
		t.Errorf("appended kinds = %v, want one ROTATE", got)
	}
	if isShareDue(t, env) {
		t.Error("the share is still due after the rotation")
	}
}

func TestRotateDueKey_AppendsNothingWhenAnotherComputerOfTheOwnerRotatedForTheEpochFirst(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addShareOfEpochFixture(t, env, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))
	env.id.id.KeyEpoch = 1
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want one share", roots, err)
	}
	env.shares.appendFn = func(_ int, entry *domainshare.LogEntry) (bool, error) {
		key := hex.EncodeToString(entry.ShareRootID)
		env.shares.logs[key] = append(env.shares.logs[key], entry)
		env.shares.moveHead(entry)
		return false, nil
	}

	isRotated, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, roots[0])

	if err != nil || isRotated {
		t.Errorf("rotated = %v, error = %v, want nothing appended once the other rotation is followed", isRotated, err)
	}
	if env.shares.appendCalls != 1 {
		t.Errorf("%d appends, want the one the other computer won", env.shares.appendCalls)
	}
}

func TestRemoveReader_EndsTheRotationDueForTheEpochOfTheAccount(t *testing.T) {
	env := newShareEnv(t)
	annaChain, _ := makeReaderAccount(t)
	boChain, _ := makeReaderAccount(t)
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	bo := newLogReader(boChain, "Bo", addedAt)
	addShareOfEpochFixture(t, env, newLogReader(annaChain, "Anna", addedAt), bo)
	env.id.id.KeyEpoch = 2
	if !isShareDue(t, env) {
		t.Fatal("the share is not due before the removal")
	}

	if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", bo.Fingerprint); err != nil {
		t.Fatal(err)
	}

	if got := listAppendedKinds(env); !slices.Equal(got, []domainshare.LogKind{domainshare.LogRemoveReader}) {
		t.Errorf("appended kinds = %v, want only REMOVE_READER", got)
	}
	if isShareDue(t, env) {
		t.Error("the share is due after the removal sealed a key at the epoch of the account")
	}
}

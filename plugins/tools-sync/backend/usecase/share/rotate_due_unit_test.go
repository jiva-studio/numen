package share

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func addMarkedShareFixture(t *testing.T, env *shareEnv, mark uint32, readers ...domainshare.Reader) []byte {
	t.Helper()
	shareID := bytes.Repeat([]byte{0x61}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x62}, 32)), readers, domainshare.PhaseActive)
	env.shares.summaries[len(env.shares.summaries)-1].Rotation = domainshare.RotationMark{Epoch: mark, IsSet: true}
	return shareID
}

func listAppendedKinds(env *shareEnv) []domainshare.LogKind {
	kinds := make([]domainshare.LogKind, len(env.shares.appended))
	for i, entry := range env.shares.appended {
		kinds[i] = entry.Kind
	}
	return kinds
}

func TestAddReader_AppendsARotationFirstToAShareMarkedForOne(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	_, code := makeReaderAccount(t)
	addMarkedShareFixture(t, env, 0, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))

	if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{VaultID: unitShareVault, Folder: "Food", Code: code, Label: "Bo"}); err != nil {
		t.Fatal(err)
	}

	want := []domainshare.LogKind{domainshare.LogRotate, domainshare.LogAddReader}
	if got := listAppendedKinds(env); !slices.Equal(got, want) {
		t.Fatalf("appended kinds = %v, want %v", got, want)
	}
	if epoch := env.shares.appended[1].Epoch; epoch != 1 {
		t.Errorf("the reader is added at epoch %d, want 1", epoch)
	}
}

func TestRemoveReaderAndStopShare_AppendNoRotationFirst(t *testing.T) {
	annaChain, _ := makeReaderAccount(t)
	boChain, _ := makeReaderAccount(t)
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	anna, bo := newLogReader(annaChain, "Anna", addedAt), newLogReader(boChain, "Bo", addedAt)
	cases := map[string]struct {
		run  func(env *shareEnv) error
		want domainshare.LogKind
	}{
		"remove a reader": {
			run: func(env *shareEnv) error {
				return NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", bo.Fingerprint)
			},
			want: domainshare.LogRemoveReader,
		},
		"stop sharing": {
			run: func(env *shareEnv) error {
				return NewStopShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food")
			},
			want: domainshare.LogClose,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			env := newShareEnv(t)
			addMarkedShareFixture(t, env, 0, anna, bo)

			if err := c.run(env); err != nil {
				t.Fatal(err)
			}

			if got := listAppendedKinds(env); !slices.Equal(got, []domainshare.LogKind{c.want}) {
				t.Errorf("appended kinds = %v, want only %v", got, c.want)
			}
		})
	}
}

func TestAddReader_AppendsNoRotationToAShareThatPassedTheMark(t *testing.T) {
	env := newShareEnv(t)
	annaChain, _ := makeReaderAccount(t)
	boChain, _ := makeReaderAccount(t)
	_, code := makeReaderAccount(t)
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	removed := newLogReader(boChain, "Bo", addedAt)
	removed.RemovedAt = addedAt.Add(time.Hour)
	addMarkedShareFixture(t, env, 0, newLogReader(annaChain, "Anna", addedAt), removed)

	if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{VaultID: unitShareVault, Folder: "Food", Code: code, Label: "Chandra"}); err != nil {
		t.Fatal(err)
	}

	if got := listAppendedKinds(env); !slices.Equal(got, []domainshare.LogKind{domainshare.LogAddReader}) {
		t.Errorf("appended kinds = %v, want only ADD_READER: the removal of Bo moved the key past the mark", got)
	}
}

func readMarkedRoot(t *testing.T, env *shareEnv) domainshare.Root {
	t.Helper()
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil || len(roots) != 1 || !roots[0].IsRotationDue() {
		t.Fatalf("shares = %+v, error = %v, want one share due for a rotation", roots, err)
	}
	return roots[0]
}

func TestRotateDueKey_AppendsARotationToAMarkedShare(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addMarkedShareFixture(t, env, 0, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))

	isRotated, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, readMarkedRoot(t, env))

	if err != nil || !isRotated {
		t.Fatalf("rotated = %v, error = %v, want a rotation", isRotated, err)
	}
	if got := listAppendedKinds(env); !slices.Equal(got, []domainshare.LogKind{domainshare.LogRotate}) || env.shares.appended[0].Epoch != 1 {
		t.Errorf("appended kinds = %v, want one ROTATE at epoch 1", got)
	}
}

func TestRotateDueKey_AppendsNothingWhenAnotherComputerOfTheOwnerRotatedFirst(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addMarkedShareFixture(t, env, 0, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))
	root := readMarkedRoot(t, env)
	env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) {
		env.shares.summaries[0].Rotation = domainshare.RotationMark{Epoch: 0, IsSet: false}
		return false, nil
	}

	isRotated, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, root)

	if err != nil || isRotated {
		t.Errorf("rotated = %v, error = %v, want nothing appended once the mark is gone", isRotated, err)
	}
	if env.shares.appendCalls != 1 {
		t.Errorf("%d appends, want the one the other computer won", env.shares.appendCalls)
	}
}

func TestRotateDueKey_SendsTheReaderRevokesReadWithTheChains(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addMarkedShareFixture(t, env, 0, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))
	env.shares.readerRevokes = 5

	if _, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, readMarkedRoot(t, env)); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(env.shares.sentRevokes, []uint64{5}) {
		t.Errorf("reader revokes sent = %v, want [5]", env.shares.sentRevokes)
	}
}

func TestRotateDueKey_AppendsNothingWhileTheChainsOfTheReadersCannotBeRead(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addMarkedShareFixture(t, env, 0, newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)))
	env.shares.chainsErr = errors.New("the server is unreachable")

	isRotated, err := NewRotateDueKey(env.deps.wire()).Execute(t.Context(), unitShareVault, readMarkedRoot(t, env))

	if err != nil || isRotated || env.shares.appendCalls != 0 {
		t.Errorf("rotated = %v, error = %v, %d appends, want none", isRotated, err, env.shares.appendCalls)
	}
}

func TestReadShares_ReturnsTheRotationMarkOfTheLogHeadItFollowed(t *testing.T) {
	env := newShareEnv(t)
	anna, _ := makeReaderAccount(t)
	addActiveShareFixture(t, env, bytes.Repeat([]byte{0x61}, 16), "Food", [32]byte(bytes.Repeat([]byte{0x62}, 32)),
		[]domainshare.Reader{newLogReader(anna, "Anna", time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC))}, domainshare.PhaseActive)
	head := env.shares.summaries[0]
	listedBefore := head
	listedBefore.HeadVersion--
	listedAfter := head
	listedAfter.Rotation = domainshare.RotationMark{Epoch: 0, IsSet: true}
	env.shares.summaries, env.shares.later = []domainshare.Summary{listedBefore}, []domainshare.Summary{listedAfter}

	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if err != nil || len(roots) != 1 || !roots[0].IsRotationDue() {
		t.Errorf("shares = %+v, error = %v, want the share due for a rotation: the mark of the head the log was followed to", roots, err)
	}
}

package accounttest

import (
	"bytes"
	"crypto/rand"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func getWords(t *testing.T) []string {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return words.List()
}

func TestStartRestore_ReplacesTheIdentityTheFakeHadWithTheIdentityOfTheWords(t *testing.T) {
	fake := NewFake(t, "md.numen.a")
	before := fake.Public()

	fake.StartRestore(getWords(t))

	after := fake.Public()
	if after.AccountFingerprint == "" || after.AccountFingerprint == before.AccountFingerprint || fake.pending == nil {
		t.Errorf("public = %+v, pending = %v, want the identity of the words and its join pending", after, fake.pending)
	}
}

func TestSealData_RefusesPlainOver32KiBAsTheHostDoes(t *testing.T) {
	fake := NewFake(t, "md.numen.a")
	s := &service{fake: fake}
	sealRequest := func(size int) *connect.Request[v1.SealDataRequest] {
		return connect.NewRequest(&v1.SealDataRequest{Context: []byte("c"), Plain: bytes.Repeat([]byte{1}, size)})
	}

	_, over := s.SealData(t.Context(), sealRequest(maxSealPlain+1))
	_, exact := s.SealData(t.Context(), sealRequest(maxSealPlain))

	if connect.CodeOf(over) != connect.CodeInvalidArgument || exact != nil {
		t.Errorf("over = %v, exact = %v, want INVALID_ARGUMENT for 32 KiB + 1 and success for 32 KiB", over, exact)
	}
}

func TestCompleteRestore_RefusesWhenItsRestoreWasReplacedAndKeepsTheNewOne(t *testing.T) {
	fake := NewFake(t, "md.numen.a")
	fake.StartRestore(getWords(t))
	second := getWords(t)
	fake.completeHook = func() { fake.StartRestore(second) }
	s := &service{fake: fake}

	response, err := s.CompleteRestore(t.Context(), connect.NewRequest(&v1.CompleteRestoreRequest{}))

	if err != nil {
		t.Fatalf("CompleteRestore() = %v", err)
	}
	if response.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE {
		t.Errorf("error = %v, want ERROR_CODE_NO_PENDING_RESTORE", response.Msg.GetError())
	}
	if fake.pending == nil || fake.Public().AccountFingerprint == "" {
		t.Errorf("public = %+v, pending = %v, want the identity of the second restore and its join pending", fake.Public(), fake.pending)
	}
}

func TestReadOrCreate_CreatesTheIdentityAfterARefusedRestore(t *testing.T) {
	fake := NewFake(t, "md.numen.a")
	fake.StartRestore(getWords(t))
	s := &service{fake: fake}
	refused, err := s.CompleteRestore(t.Context(), connect.NewRequest(&v1.CompleteRestoreRequest{Chain: []byte("broken")}))
	if err != nil || refused.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID_CHAIN {
		t.Fatalf("CompleteRestore() = %v, %v, want ERROR_CODE_INVALID_CHAIN", refused, err)
	}

	_, code, err := fake.readOrCreate()

	if err != nil || code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("readOrCreate() = %v, %v, want an identity", code, err)
	}
}

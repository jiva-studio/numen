package identity_test

import (
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func getOrCreate(t *testing.T, h *windowidentity.Handler) *v1.IdentityInfo {
	t.Helper()
	answer, err := h.GetOrCreateIdentity(t.Context(), connect.NewRequest(&v1.GetOrCreateIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("answer = %v", answer.Msg)
	}
	return answer.Msg.GetIdentity()
}

func readKeptWords(t *testing.T, h *windowidentity.Handler) []string {
	t.Helper()
	answer, err := h.GetRecoveryWords(t.Context(), connect.NewRequest(&v1.GetRecoveryWordsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return answer.Msg.GetWords()
}

func TestGetOrCreateIdentity_AnswersAnIdentityThatIsNotBackedUp(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())

	created := getOrCreate(t, h)

	read, err := h.GetIdentity(t.Context(), connect.NewRequest(&v1.GetIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if created.GetAccountFingerprint() == "" || read.Msg.GetIdentity().GetAccountFingerprint() != created.GetAccountFingerprint() {
		t.Errorf("created %v, read %v", created, read.Msg.GetIdentity())
	}
	if read.Msg.GetIdentity().GetIsBackedUp() {
		t.Error("an automatic identity reads as backed up")
	}
}

func TestGetOrCreateIdentity_AnswersKeyStoreFailedWhenTheKeyStoreRefuses(t *testing.T) {
	t.Parallel()
	keys := newKeys()
	keys.setFails = errors.New("the keychain is locked")
	h := newHandler(keys)

	answer, err := h.GetOrCreateIdentity(t.Context(), connect.NewRequest(&v1.GetOrCreateIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED || answer.Msg.GetIdentity() != nil {
		t.Errorf("answer = %v, want KEY_STORE_FAILED and no identity", answer.Msg)
	}
}

func TestConfirmRecoveryWords_MakesTheBackupAfterThreeRightWords(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())
	getOrCreate(t, h)
	words := readKeptWords(t, h)
	if len(words) != 12 {
		t.Fatalf("kept words = %d, want 12", len(words))
	}

	answer, err := h.ConfirmRecoveryWords(t.Context(), connect.NewRequest(&v1.ConfirmRecoveryWordsRequest{Answers: []*v1.RecoveryWordAnswer{
		{Position: 3, Word: words[2]}, {Position: 7, Word: words[6]}, {Position: 11, Word: words[10]},
	}}))
	if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("answer = %v, %v", answer, err)
	}
	read, err := h.GetIdentity(t.Context(), connect.NewRequest(&v1.GetIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !read.Msg.GetIdentity().GetIsBackedUp() {
		t.Error("the identity is not backed up after the check")
	}
	gone, err := h.GetRecoveryWords(t.Context(), connect.NewRequest(&v1.GetRecoveryWordsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if gone.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND || len(gone.Msg.GetWords()) != 0 {
		t.Errorf("words after the backup = %v, want NOT_FOUND and none", gone.Msg)
	}
}

func TestConfirmRecoveryWords_AnswersInvalidWordsWithThePositionOfAWrongWord(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())
	getOrCreate(t, h)
	words := readKeptWords(t, h)
	wrong := "zoo"
	if words[6] == wrong {
		wrong = "abandon"
	}

	answer, err := h.ConfirmRecoveryWords(t.Context(), connect.NewRequest(&v1.ConfirmRecoveryWordsRequest{Answers: []*v1.RecoveryWordAnswer{
		{Position: 3, Word: words[2]}, {Position: 7, Word: wrong}, {Position: 11, Word: words[10]},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID_WORDS || !strings.Contains(answer.Msg.GetDetail(), "7") || strings.Contains(answer.Msg.GetDetail(), wrong) {
		t.Errorf("answer = %v, want INVALID_WORDS naming position 7 and no word", answer.Msg)
	}
	if len(readKeptWords(t, h)) != 12 {
		t.Error("a wrong word deleted the kept words")
	}
}

func TestSaveRecoveryKit_SavesTheStoredWordsWithoutAProof(t *testing.T) {
	t.Parallel()
	saver := &kitSaver{}
	h := newHandlerWith(newKeys(), saver)
	created := getOrCreate(t, h)

	answer, err := h.SaveRecoveryKit(t.Context(), connect.NewRequest(&v1.SaveRecoveryKitRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !answer.Msg.GetIsSaved() || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("answer = %v", answer.Msg)
	}
	if kit := saver.getLast(t); kit.AccountFingerprint != created.GetAccountFingerprint() {
		t.Error("no kit of the identity was saved")
	}
}

func TestSaveRecoveryKit_AnswersNoIdentityWithoutAProofOnADeviceWithout(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())

	answer, err := h.SaveRecoveryKit(t.Context(), connect.NewRequest(&v1.SaveRecoveryKitRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_IDENTITY || answer.Msg.GetIsSaved() {
		t.Errorf("answer = %v, want NO_IDENTITY", answer.Msg)
	}
}

func TestStartRestore_ReplacesAnIdentityThatIsNotBackedUpWhenAsked(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())
	getOrCreate(t, h)

	plain, err := h.StartRestore(t.Context(), connect.NewRequest(&v1.StartRestoreRequest{Words: getLegalWords(), ConfirmUnmarked: true}))
	if err != nil || plain.Msg.GetError() != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Fatalf("a restore over the identity without the replace = %v, %v; want ALREADY_EXISTS", plain, err)
	}
	replacing, err := h.StartRestore(t.Context(), connect.NewRequest(&v1.StartRestoreRequest{
		Words: getLegalWords(), ConfirmUnmarked: true, ReplaceUnsavedIdentity: true,
	}))
	if err != nil || replacing.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the replacing restore = %v, %v", replacing, err)
	}
	read, err := h.GetIdentity(t.Context(), connect.NewRequest(&v1.GetIdentityRequest{}))
	if err != nil || read.Msg.GetIdentity() != nil {
		t.Errorf("the identity read while the restore waits = %v, %v; want none", read, err)
	}
}

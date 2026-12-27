package identity_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func startRestore(t *testing.T, h *windowidentity.Handler, words []string) *v1.StartRestoreResponse {
	t.Helper()
	answer, err := h.StartRestore(t.Context(), connect.NewRequest(&v1.StartRestoreRequest{Words: words, ConfirmUnmarked: true}))
	if err != nil {
		t.Fatalf("StartRestore() error = %v", err)
	}
	return answer.Msg
}

func TestStartRestore_WritesTheIdentityOfTheWordsThatGetIdentityReturns(t *testing.T) {
	t.Parallel()
	keys := newKeys()
	h := newHandler(keys)

	answer := startRestore(t, h, getLegalWords())

	if answer.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || answer.GetDetail() != "" {
		t.Errorf("answer = %v, want no error", answer)
	}
	if _, hasIdentity := keys.keys["identity"]; !hasIdentity {
		t.Errorf("the key store holds %v, want the restored identity", keys.keys)
	}
	got, err := h.GetIdentity(t.Context(), connect.NewRequest(&v1.GetIdentityRequest{}))
	if err != nil || got.Msg.GetIdentity() == nil || !got.Msg.GetIdentity().GetIsBackedUp() {
		t.Errorf("GetIdentity() = %v, %v, want the restored identity, backed up", got, err)
	}
}

func TestStartRestore_RefusesWordsThatAreNotValidWithoutEchoingAWord(t *testing.T) {
	t.Parallel()
	keys := newKeys()
	h := newHandler(keys)
	words := getLegalWords()
	words[3] = "numen"

	answer := startRestore(t, h, words)

	if answer.GetError() != v1.ErrorCode_ERROR_CODE_INVALID_WORDS {
		t.Fatalf("answer = %v, want the code of words that are not valid", answer)
	}
	for _, word := range append(words, "legal") {
		if strings.Contains(answer.GetDetail(), word) {
			t.Errorf("detail %q echoes the word %q", answer.GetDetail(), word)
		}
	}
	checksum := startRestore(t, h, strings.Fields(strings.Repeat("abandon ", 12)))
	if checksum.GetError() != v1.ErrorCode_ERROR_CODE_INVALID_WORDS || strings.Contains(checksum.GetDetail(), "abandon") {
		t.Errorf("checksum answer = %v", checksum)
	}
	if len(keys.keys) != 0 {
		t.Errorf("the key store holds %v after refused words, want nothing", keys.keys)
	}
}

func TestStartRestore_RefusesADeviceThatHasAnIdentity(t *testing.T) {
	t.Parallel()
	h := newHandler(newKeys())
	createWithNewWords(t, h)

	answer := startRestore(t, h, getLegalWords())

	if answer.GetError() != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("answer = %v, want the code of an identity that exists", answer)
	}
}

func TestNewService_AnswersUnimplementedForStartRestoreWhereTheInstallationHasNoKeyStore(t *testing.T) {
	t.Parallel()
	service := windowidentity.NewService(nil)

	_, err := service.StartRestore(t.Context(), connect.NewRequest(&v1.StartRestoreRequest{Words: getLegalWords()}))

	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("error = %v, want Unimplemented", err)
	}
}

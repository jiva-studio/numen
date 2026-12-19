//go:build darwin && !ios

package usercheck

import (
	"errors"
	"strings"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestReadReplyPassesAPassedCheck(t *testing.T) {
	if err := readReply(reply{isPassed: true}); err != nil {
		t.Errorf("error = %v, want nil", err)
	}
}

func TestReadReplyPassesAnAccountWithoutPassword(t *testing.T) {
	if err := readReply(reply{code: passcodeNotSet, description: "Passcode not set."}); err != nil {
		t.Errorf("error = %v, want nil", err)
	}
}

func TestReadReplyFailsAClosedCheckWithItsDescription(t *testing.T) {
	err := readReply(reply{code: -2, description: "Canceled by user."})
	if !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Fatalf("error = %v, want ErrUserCheckFailed", err)
	}
	if !strings.Contains(err.Error(), "Canceled by user.") {
		t.Errorf("error = %q, want the description of LocalAuthentication", err)
	}
}

func TestReadReplyNamesTheCodeOfAFailureWithoutDescription(t *testing.T) {
	err := readReply(reply{code: -1})
	if !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Fatalf("error = %v, want ErrUserCheckFailed", err)
	}
	if !strings.Contains(err.Error(), "-1") {
		t.Errorf("error = %q, want the code of LocalAuthentication", err)
	}
}

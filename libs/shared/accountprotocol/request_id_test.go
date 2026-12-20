package accountprotocol_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

func TestCheckRequestID_AcceptsOnlyTheShapeOfTheProtocol(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		name, id   string
		isAccepted bool
	}{
		{"a random uuid", "0b6f6a1e-4c1d-4a6e-9a51-3f3f2b9c7d10", true},
		{"one letter", "a", true},
		{"the last letter of each case", "zZ", true},
		{"64 bytes", strings.Repeat("A_9-", 16), true},
		{"empty", "", false},
		{"65 bytes", strings.Repeat("a", 65), false},
		{"a space", "a b", false},
		{"a zero byte", "a\x00b", false},
		{"a letter outside ASCII", "é", false},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			err := accountprotocol.CheckRequestID(one.id)
			if one.isAccepted && err != nil {
				t.Fatalf("CheckRequestID(%q) = %v, want nil", one.id, err)
			}
			if !one.isAccepted && !errors.Is(err, accountprotocol.ErrInvalidRequestID) {
				t.Fatalf("CheckRequestID(%q) = %v, want ErrInvalidRequestID", one.id, err)
			}
		})
	}
}

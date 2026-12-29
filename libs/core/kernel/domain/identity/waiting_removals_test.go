package identity_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestParseWaitingRemovals_ReadsTheTextOfEncode(t *testing.T) {
	written := identity.WaitingRemovals{Device: []byte("laptop"), Removals: []identity.WaitingRemoval{
		{Device: []byte("phone"), Progress: identity.RevokeHeld},
		{Device: []byte("tablet"), Progress: identity.RevokeFailed, FailureReason: "refused; try: again"},
		{Device: []byte("watch")},
	}}

	read, isRead := identity.ParseWaitingRemovals(written.Encode())

	if !isRead || !reflect.DeepEqual(read, written) {
		t.Errorf("read = %+v (%v), want %+v", read, isRead, written)
	}
}

func TestEncode_ShortensALongReasonAtALetter(t *testing.T) {
	cases := map[string]struct{ reason, want string }{
		"200 bytes":              {reason: strings.Repeat("a", 200), want: strings.Repeat("a", 200)},
		"201 bytes":              {reason: strings.Repeat("a", 201), want: strings.Repeat("a", 200)},
		"a letter over the edge": {reason: strings.Repeat("a", 199) + "яя", want: strings.Repeat("a", 199)},
	}
	for name, c := range cases {
		written := identity.WaitingRemovals{Device: []byte("laptop"), Removals: []identity.WaitingRemoval{
			{Device: []byte("phone"), Progress: identity.RevokeFailed, FailureReason: c.reason},
		}}

		read, isRead := identity.ParseWaitingRemovals(written.Encode())

		if !isRead || len(read.Removals) != 1 || read.Removals[0].FailureReason != c.want {
			t.Errorf("%s: read = %+v (%v), want the reason %q", name, read, isRead, c.want)
		}
	}
}

func TestParseWaitingRemovals_RefusesAnyOtherText(t *testing.T) {
	for name, text := range map[string]string{
		"an empty text":                          "",
		"a device not in base64":                 "?",
		"a removal without fields":               "bGFwdG9w;cGhvbmU",
		"a field too many":                       "bGFwdG9w;cGhvbmU:1::",
		"a removal of no device":                 "bGFwdG9w;:1:",
		"a removed device that is not in base64": "bGFwdG9w;?:1:",
		"a reason that is not in base64":         "bGFwdG9w;cGhvbmU:4:?",
		"a progress that is no number":           "bGFwdG9w;cGhvbmU:x:",
		"a progress below the first":             "bGFwdG9w;cGhvbmU:-1:",
		"a progress above the last":              "bGFwdG9w;cGhvbmU:5:",
	} {
		if read, isRead := identity.ParseWaitingRemovals(text); isRead {
			t.Errorf("%s: read = %+v, want it refused", name, read)
		}
	}
}

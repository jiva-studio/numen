package session_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

func TestTruncateText_ReturnsAtMostTheLimitOfCharacters(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ text, want string }{
		"shorter than the limit":          {text: "short", want: "short"},
		"of the limit":                    {text: "Привет", want: "Привет"},
		"longer than the limit":           {text: "Приветмир", want: "Привет"},
		"of the limit with invalid bytes": {text: "\xff\xff\xff\xff\xff\xff", want: "\xff\xff\xff\xff\xff\xff"},
	} {
		if got := session.TruncateText(tc.text, 6); got != tc.want {
			t.Errorf("a text %s: TruncateText = %q, want %q", name, got, tc.want)
		}
	}
}

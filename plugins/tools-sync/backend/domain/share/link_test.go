package share_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestCleanDeviceName_ShortensAndNeverEmpty(t *testing.T) {
	if got := share.CleanDeviceName("  \n"); got != "Unknown device" {
		t.Errorf("name = %q, want Unknown device", got)
	}
	if got := share.CleanDeviceName("My\x00 Mac\tBook"); got != "My MacBook" {
		t.Errorf("name = %q, want %q", got, "My MacBook")
	}
	exact := strings.Repeat("a", 120)
	if got := share.CleanDeviceName(exact); got != exact {
		t.Errorf("len(name) = %d, want 120", len(got))
	}
	exactUTF8 := strings.Repeat("é", 60)
	if got := share.CleanDeviceName(exactUTF8); got != exactUTF8 {
		t.Errorf("120-byte UTF-8 name = %q, want unchanged", got)
	}
	if got := share.CleanDeviceName(strings.Repeat("é", 61)); len(got) != 120 {
		t.Errorf("trimmed UTF-8 name has %d bytes, want 120", len(got))
	}
	if got := share.CleanDeviceName(strings.Repeat("a", 500)); len(got) != 120 {
		t.Errorf("name has %d bytes, want 120", len(got))
	}
}

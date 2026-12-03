package errorwire

import (
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestGetCodeAndGetText_NameTheCapOfAFolderAndTheNameTooLong(t *testing.T) {
	for name, one := range map[string]struct {
		err      error
		wantText string
	}{
		"the most readers":      {err: fmt.Errorf("add: %w", share.ErrShareFull), wantText: "The folder has the most readers (10,000)"},
		"a full log":            {err: fmt.Errorf("rotate: %w", share.ErrShareLogFull), wantText: "This folder has had too many sharing changes; stop sharing it and share it again"},
		"a name over 200 bytes": {err: fmt.Errorf("add: %w", share.ErrLabelTooLong), wantText: "The name is too long"},
	} {
		if got := GetCode(one.err); got != server.CodeFailedPrecondition {
			t.Errorf("%s: code = %q, want %q", name, got, server.CodeFailedPrecondition)
		}
		if got := GetText(one.err); got != one.wantText {
			t.Errorf("%s: text = %q, want %q", name, got, one.wantText)
		}
	}
}

package edit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type names map[string][]string

func (n names) ListNamedPaths(_ context.Context, _ domain.VaultID, name string) ([]string, error) {
	return n[name], nil
}

type failingNames struct{ err error }

func (f failingNames) ListNamedPaths(context.Context, domain.VaultID, string) ([]string, error) {
	return nil, f.err
}

func TestANoteIsAddressedByItsNameUnlessAnotherSharesIt(t *testing.T) {
	vault := names{
		"Fast":    {"sub/Fast.md"},
		"Slow":    {"a/Slow.md", "b/Slow.md"},
		"Note":    {"Note.md", "a/Note.md"},
		".hidden": {"a/.hidden", "b/.hidden"},
		"x":       {"a/x.md", "b/x.md"},
		"b.c":     {"b.c.md", "a/b.c.md"},
	}
	for _, c := range []struct{ name, path, want string }{
		{"the only note of the name", "sub/Fast.md", "Fast"},
		{"a name of two notes", "a/Slow.md", "a/Slow"},
		{"a note named like one at the root", "a/Note.md", "a/Note"},
		{"a note the index does not hold yet", "a/New.md", "New"},
		{"a name that starts with a dot", "a/.hidden", "a/.hidden"},
		{"a name of one letter", "a/x.md", "a/x"},
		{"a name with a dot inside", "a/b.c.md", "a/b.c"},
	} {
		got, err := edit.GetAddress(t.Context(), vault, "v1", c.path)
		if err != nil || got != (domain.Address{Scheme: domain.SchemeName, Value: c.want}) {
			t.Errorf("%s: GetAddress(%q) = %+v, %v, want the name %q", c.name, c.path, got, err, c.want)
		}
	}
}

func TestANoteWhoseNameEndsALinkHasNoAddress(t *testing.T) {
	for _, path := range []string{"a/C#.md", "study/Study #1.md", "study/#1.md", "study/Verbs | strong.md"} {
		vault := names{domain.GetBasename(path): {path}}
		if got, err := edit.GetAddress(t.Context(), vault, "v1", path); !errors.Is(err, edit.ErrUnaddressable) {
			t.Errorf("GetAddress(%q) = %+v, %v, want ErrUnaddressable", path, got, err)
		}
	}
}

func TestGetAddressFailsWithoutAPathOrAnIndex(t *testing.T) {
	if _, err := edit.GetAddress(t.Context(), names{}, "v1", ""); err == nil {
		t.Error("an empty path has an address")
	}
	unreadable := errors.New("the index cannot be read")
	if _, err := edit.GetAddress(t.Context(), failingNames{unreadable}, "v1", "Fast.md"); !errors.Is(err, unreadable) {
		t.Errorf("got %v, want %v", err, unreadable)
	}
}

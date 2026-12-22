package hosttest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
)

func TestCreateRelatedNoteCreatesTheNoteInTheFolderOfFromWithTheInverseLink(t *testing.T) {
	v := hosttest.New("Birds")
	v.WriteFile("waders/Heron.md", "# Heron\nThe heron nests by the reeds.\n")

	created, err := v.CreateRelatedNote(t.Context(), "waders/Heron.md", domain.RoleParent, "Wading birds")
	if err != nil {
		t.Fatal(err)
	}

	if created != "waders/Wading birds.md" {
		t.Fatalf("the note was created at %s, want waders/Wading birds.md", created)
	}
	content, _ := v.ReadContent(created)
	if !strings.Contains(content, "to: Heron") || !strings.Contains(content, "role: child") {
		t.Errorf("the created note is %q, want a child link to Heron", content)
	}
}

func TestCreateRelatedNoteWithoutATitleUsesTheFirstFreeUntitledName(t *testing.T) {
	v := hosttest.New("Birds")
	v.WriteFile("Heron.md", "# Heron\n")
	v.WriteFile("Untitled note.md", "")

	created, err := v.CreateRelatedNote(t.Context(), "Heron.md", domain.RoleJump, "")
	if err != nil || created != "Untitled note 2.md" {
		t.Errorf("CreateRelatedNote = %q, %v, want Untitled note 2.md", created, err)
	}
}

func TestCreateRelatedNoteRejectsATakenTitleAndARoleThatIsNoConnection(t *testing.T) {
	v := hosttest.New("Birds")
	v.WriteFile("Heron.md", "# Heron\n")
	v.WriteFile("Egret.md", "# Egret\n")

	if _, err := v.CreateRelatedNote(t.Context(), "Heron.md", domain.RoleJump, "Egret"); !errors.Is(err, host.ErrAlreadyExists) {
		t.Errorf("a taken title gave %v, want host.ErrAlreadyExists", err)
	}
	if _, err := v.CreateRelatedNote(t.Context(), "Heron.md", domain.RoleRef, "Stork"); err == nil {
		t.Error("the role ref created a note")
	}
	if content, isThere := v.ReadContent("Egret.md"); !isThere || content != "# Egret\n" {
		t.Errorf("Egret.md is %q, want it unchanged", content)
	}
}

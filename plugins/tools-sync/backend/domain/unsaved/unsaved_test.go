package unsaved_test

import (
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/unsaved"
)

func TestGetText_CountsTheFiles(t *testing.T) {
	if got := unsaved.GetText(1); got != "1 file from the sync server could not be saved on this computer" {
		t.Errorf("text of one = %q", got)
	}
	if got := unsaved.GetText(3); got != "3 files from the sync server could not be saved on this computer" {
		t.Errorf("text of three = %q", got)
	}
}

func TestGetDetail_NamesThePathsWithinTheLimit(t *testing.T) {
	if got := unsaved.GetDetail([]string{"Projects", "Food/Soup.md"}, 100); got != "Projects, Food/Soup.md" {
		t.Errorf("detail = %q, want both paths", got)
	}
	got := unsaved.GetDetail([]string{"Ära.md"}, 1)
	if got != "" || !utf8.ValidString(got) {
		t.Errorf("detail cut inside a letter = %q, want the letter dropped", got)
	}
	if got := unsaved.GetDetail([]string{"Ära.md"}, 2); got != "Ä" {
		t.Errorf("detail cut after a letter = %q, want %q", got, "Ä")
	}
}

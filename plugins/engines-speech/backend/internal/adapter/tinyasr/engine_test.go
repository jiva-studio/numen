package tinyasr

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestTheLibraryIsLookedUpBesideTheFolderOfTheProgram(t *testing.T) {
	got := GetLibraryPath(filepath.Join("plugins", "speech", "bin", "engines-speech"))
	if want := filepath.Join("plugins", "speech", "library", runtime.GOOS+"_"+runtime.GOARCH); filepath.Dir(got) != want {
		t.Errorf("the library is looked up at %s, want it in %s", got, want)
	}
}

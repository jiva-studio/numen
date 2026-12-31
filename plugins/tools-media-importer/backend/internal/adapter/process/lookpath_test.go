package process

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLookPathPrefersTheProgramTheHostProvisioned(t *testing.T) {
	provisioned := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(provisioned, []byte("program"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NUMEN_YT_DLP", provisioned)
	t.Setenv("NUMEN_FFMPEG", provisioned)

	for _, name := range []string{"yt-dlp", "ffmpeg"} {
		got, err := (Runner{}).LookPath(name)
		if err != nil || got != provisioned {
			t.Errorf("LookPath(%q) = %q, %v, want %q", name, got, err, provisioned)
		}
	}
}

func TestLookPathIgnoresAProvisionedProgramThatIsNotThere(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	for _, path := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()} {
		t.Setenv("NUMEN_FFMPEG", path)
		if got, err := (Runner{}).LookPath("ffmpeg"); err == nil {
			t.Errorf("LookPath with %q = %q, want an error", path, got)
		}
	}
}

func TestRunnerEnvironReportErrorAndDefaultLookPath(t *testing.T) {
	var r Runner
	if env := r.Environ(); env == nil {
		t.Error("Environ() = nil, want environment slice")
	}
	r.ReportError("probe", errors.New("boom"))
	t.Setenv("PATH", t.TempDir())
	if _, err := r.LookPath("unprovisioned-tool"); err == nil {
		t.Error("LookPath(unprovisioned-tool) returned nil error")
	}
}

package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// argsOfMain is the variable under which a test hands its own binary the arguments of a run of main in a process
// of its own.
const argsOfMain = "NUMEN_TEST_NOTES_MAIN_ARGS"

func runMain(t *testing.T, complaints io.Writer, args ...string) string {
	t.Helper()
	origArgs := os.Args
	origFlags := flag.CommandLine
	origStdout := os.Stdout
	t.Cleanup(func() {
		os.Args = origArgs
		flag.CommandLine = origFlags
		os.Stdout = origStdout
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = w
	os.Args = append([]string{"numen-notes"}, args...)
	flag.CommandLine = flag.NewFlagSet("numen-notes", flag.ContinueOnError)
	flag.CommandLine.SetOutput(complaints)

	main()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestMainVersion(t *testing.T) {
	if args, isChild := os.LookupEnv(argsOfMain); isChild {
		os.Args = append([]string{"numen-notes"}, strings.Fields(args)...)
		flag.CommandLine = flag.NewFlagSet("numen-notes", flag.ExitOnError)
		main()
		os.Exit(0)
	}

	if out := runMain(t, io.Discard, "-version"); !strings.HasPrefix(out, "numen-notes ") {
		t.Errorf("stdout = %q, want prefix %q", out, "numen-notes ")
	}

	t.Run("a version that cannot be written ends the command with a fault", func(t *testing.T) {
		readOnly, err := openReadOnly(t)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if closeErr := readOnly.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		command := exec.CommandContext(t.Context(), self, "-test.run=^TestMainVersion$")
		command.Env = append(os.Environ(), argsOfMain+"=-version")
		command.Stdout = readOnly
		command.Stderr = &stderr

		err = command.Run()

		var exited *exec.ExitError
		if !errors.As(err, &exited) || exited.ExitCode() != 1 {
			t.Fatalf("the command ended with %v, want exit status 1; it wrote %q", err, stderr.String())
		}
		if !strings.HasPrefix(stderr.String(), "numen-notes: ") {
			t.Errorf("stderr = %q, want the fault after %q", stderr.String(), "numen-notes: ")
		}
	})
}

// Every flag a person may give a launch is read, and a scale left out is none, so the settings decide it.
func TestMainReadsEveryFlagOfALaunch(t *testing.T) {
	dir := t.TempDir()
	given := map[string]string{
		"index":           filepath.Join(dir, "index.db"),
		"registry":        filepath.Join(dir, "vaults.json"),
		"vault":           "Garden",
		"interface-scale": "1.5",
		"text-scale":      "1.25",
		"rebuild-index":   "true",
		"safe-mode":       "true",
	}
	args := []string{"-version"}
	for name, value := range given {
		args = append(args, "-"+name+"="+value)
	}
	var complaints bytes.Buffer

	runMain(t, &complaints, args...)

	if complaints.Len() != 0 {
		t.Fatalf("the flags were refused: %s", complaints.String())
	}
	for name, want := range given {
		read := flag.CommandLine.Lookup(name)
		if read == nil || read.Value.String() != want {
			t.Errorf("-%s was read as %v, want %q", name, read, want)
		}
	}
	for _, name := range []string{"interface-scale", "text-scale"} {
		if read := flag.CommandLine.Lookup(name); read == nil || read.DefValue != "0" {
			t.Errorf("-%s left out is %v, want 0", name, read)
		}
	}
}

func openReadOnly(t *testing.T) (*os.File, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return os.Open(path)
}

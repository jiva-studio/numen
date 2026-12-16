package main

import (
	"flag"
	"io"
	"os"
	"strings"
	"testing"
)

func TestMainVersion(t *testing.T) {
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
	os.Args = []string{"numen-notes", "-version"}
	flag.CommandLine = flag.NewFlagSet("numen-notes", flag.ContinueOnError)

	main()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "numen-notes ") {
		t.Errorf("stdout = %q, want prefix %q", string(out), "numen-notes ")
	}
}

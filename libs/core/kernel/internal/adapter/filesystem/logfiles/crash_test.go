package logfiles_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
)

const (
	childIndexVariable = "NUMEN_CRASH_TEST_INDEX"
	childEndVariable   = "NUMEN_CRASH_TEST_END"
	childPanic         = "runtime error: index out of range [1] with length 0"
)

func TestMain(m *testing.M) {
	if index := os.Getenv(childIndexVariable); index != "" {
		runChild(index, os.Getenv(childEndVariable))
	}
	os.Exit(m.Run())
}

func runChild(index, end string) {
	if err := logfiles.NewCrashFileBesideIndex(index).SetAsCrashOutput(); err != nil {
		os.Exit(3)
	}
	if end != "panic" {
		os.Exit(0)
	}
	go func() { getVaultName(nil, len(os.Args[:1])) }()
	select {}
}

func getVaultName(names []string, at int) string {
	return names[at]
}

func runChildProcess(t *testing.T, index, end string) error {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), childIndexVariable+"="+index, childEndVariable+"="+end)
	return cmd.Run()
}

func TestPanicInAGoroutineLeavesItsReportInTheCrashFile(t *testing.T) {
	index := filepath.Join(t.TempDir(), "index.db")
	err := runChildProcess(t, index, "panic")
	if exitErr, ok := errors.AsType[*exec.ExitError](err); !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("child = %v, want exit status 2 of a panic", err)
	}

	crashes := logfiles.NewCrashFileBesideIndex(index)
	crash, found, err := crashes.ReadCrash()
	if err != nil || !found {
		t.Fatalf("ReadCrash = %v, %v", found, err)
	}
	if !strings.Contains(crash.Text, "panic: "+childPanic) || !strings.Contains(crash.Text, "goroutine ") || crash.WrittenAt.IsZero() {
		t.Errorf("crash = %+v", crash)
	}

	if err := crashes.ClearCrash(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := crashes.ReadCrash(); err != nil || found {
		t.Errorf("after ClearCrash: found = %v, err = %v", found, err)
	}
}

func TestRunWithoutACrashLeavesTheCrashFileEmpty(t *testing.T) {
	index := filepath.Join(t.TempDir(), "index.db")
	if err := runChildProcess(t, index, "exit"); err != nil {
		t.Fatalf("child = %v", err)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(index), "logs", "crash.txt"))
	if err != nil || info.Size() != 0 {
		t.Fatalf("crash file = %v, %v; want an empty file", info, err)
	}
	if _, found, err := logfiles.NewCrashFileBesideIndex(index).ReadCrash(); err != nil || found {
		t.Errorf("ReadCrash = %v, %v", found, err)
	}
}

func TestCrashFileWithoutAnIndexPathHoldsNothing(t *testing.T) {
	crashes := logfiles.NewCrashFileBesideIndex("")
	if err := crashes.SetAsCrashOutput(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := crashes.ReadCrash(); err != nil || found {
		t.Errorf("ReadCrash = %v, %v", found, err)
	}
}

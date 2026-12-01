//go:build linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
)

func TestKeygen_ReturnsWriteErrorWhenFileSizeLimitZero(t *testing.T) {
	if path := os.Getenv("EPOCHKEY_KEYGEN_FSIZE_PATH"); path != "" {
		signal.Ignore(syscall.SIGXFSZ)
		var orig syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &orig); err != nil {
			t.Fatalf("getrlimit: %v", err)
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 0, Max: orig.Max}); err != nil {
			t.Fatalf("setrlimit: %v", err)
		}
		_, runErr := runTool(t, testNow, "keygen", "-out", path)
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &orig); err != nil {
			t.Fatalf("restore rlimit: %v", err)
		}
		if !errors.Is(runErr, syscall.EFBIG) {
			t.Fatalf("keygen under zero file size limit = %v, want EFBIG", runErr)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "root.key")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestKeygen_ReturnsWriteErrorWhenFileSizeLimitZero$")
	cmd.Env = append(os.Environ(), "EPOCHKEY_KEYGEN_FSIZE_PATH="+path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("subprocess failed: %v\n%s", err, string(output))
	}
}

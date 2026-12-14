package console

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

const (
	roleEnv   = "NUMEN_TEST_CONSOLE_ROLE"
	resultEnv = "NUMEN_TEST_CONSOLE_RESULT"
	marker    = "written by the child"
)

// startChild runs this test binary without a console of its own, as Windows starts a window program.
func startChild(t *testing.T, role string, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRunChild$")
	cmd.Env = append(append(os.Environ(), roleEnv+"="+role), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	return cmd
}

func TestAttachParent_WritesUnredirectedOutputToParentConsole(t *testing.T) {
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("this test runs without a console for the child to attach to: %v", err)
	}
	if err := console.Close(); err != nil {
		t.Fatalf("close console: %v", err)
	}
	result := filepath.Join(t.TempDir(), "result")

	if out, err := startChild(t, "unredirected", resultEnv+"="+result).CombinedOutput(); err != nil {
		t.Fatalf("run child: %v\n%s", err, out)
	}

	got, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("read the child's result: %v", err)
	}
	if string(got) != "console" {
		t.Fatalf("the child's standard output is %q after AttachParent, want console", got)
	}
}

func TestAttachParent_KeepsRedirectedOutput(t *testing.T) {
	out, err := startChild(t, "redirected").Output()
	if err != nil {
		t.Fatalf("run child: %v", err)
	}
	if !strings.Contains(string(out), marker) {
		t.Fatalf("the redirected output is %q, want it to hold %q", out, marker)
	}
}

func TestRunChild(t *testing.T) {
	switch os.Getenv(roleEnv) {
	case "unredirected":
		os.Stdout = os.NewFile(0, "stdout")
		os.Stderr = os.NewFile(0, "stderr")
		AttachParent()
		kind := "none"
		var mode uint32
		if windows.GetConsoleMode(windows.Handle(os.Stdout.Fd()), &mode) == nil {
			kind = "console"
		}
		if err := os.WriteFile(os.Getenv(resultEnv), []byte(kind), 0o600); err != nil {
			t.Fatalf("write result: %v", err)
		}
	case "redirected":
		AttachParent()
		if _, err := os.Stdout.WriteString(marker + "\n"); err != nil {
			t.Fatalf("write: %v", err)
		}
	default:
		t.Skip("runs only as the child of the AttachParent tests")
	}
}

package process

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

const consoleWindowRoleEnv = "NUMEN_TEST_CONSOLE_WINDOW_ROLE"

// TestConfigureSysProcAttr_StartsChildWithoutConsoleWindow starts this test binary as a plugin would be started and
// asks it whether it has a console window.
func TestConfigureSysProcAttr_StartsChildWithoutConsoleWindow(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPrintConsoleWindow$")
	cmd.Env = append(os.Environ(), consoleWindowRoleEnv+"=child")
	configureSysProcAttr(cmd)

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run child: %v", err)
	}
	if got := strings.TrimSpace(string(out)); !strings.HasPrefix(got, "console window: 0") {
		t.Fatalf("the child reports %q, want no console window", got)
	}
}

func TestPrintConsoleWindow(t *testing.T) {
	if os.Getenv(consoleWindowRoleEnv) != "child" {
		t.Skip("runs only as the child of TestConfigureSysProcAttr_StartsChildWithoutConsoleWindow")
	}
	window, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	if _, err := os.Stdout.WriteString("console window: " + strconv.FormatUint(uint64(window), 10) + " (" + err.Error() + ")\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
}

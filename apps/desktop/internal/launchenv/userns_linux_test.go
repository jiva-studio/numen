//go:build linux

package launchenv

import (
	"os"
	"strings"
	"testing"
)

// The probe answers false where the kernel or AppArmor forbids an unprivileged user namespace, and
// true where nothing does.
func TestTheUserNamespaceProbeAgreesWithTheKernelSettings(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may make user namespaces whatever the restrictions")
	}
	forbidden := map[string]string{
		"/proc/sys/kernel/apparmor_restrict_unprivileged_userns": "1",
		"/proc/sys/kernel/unprivileged_userns_clone":             "0",
		"/proc/sys/user/max_user_namespaces":                     "0",
	}
	want := true
	for path, value := range forbidden {
		if content, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(content)) == value {
			want = false
		}
	}
	if got := canMakeUserNamespaces(); got != want {
		t.Fatalf("the probe answers %v, the kernel settings say %v", got, want)
	}
}

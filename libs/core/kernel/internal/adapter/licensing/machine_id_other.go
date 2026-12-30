//go:build (!darwin || ios) && !windows

package licensing

import (
	"context"
	"fmt"
	"os"
	"strings"
)

type machineIDFileReader struct {
	paths []string
}

func readPlatformMachineID(ctx context.Context) (string, error) {
	reader := machineIDFileReader{
		paths: []string{"/etc/machine-id", "/var/lib/dbus/machine-id"},
	}
	return reader.read(ctx)
}

func (r machineIDFileReader) read(ctx context.Context) (string, error) {
	for _, path := range r.paths {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("read machine id: %w", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if trimmed := strings.TrimSpace(string(data)); trimmed != "" {
			return trimmed, nil
		}
	}
	return "", nil
}

//go:build darwin && !ios

package licensing

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const machineIDCommandTimeout = 5 * time.Second

func readPlatformMachineID(ctx context.Context) (string, error) {
	command := boundedCommand{
		timeout: machineIDCommandTimeout,
		name:    "ioreg",
		args:    []string{"-rd1", "-c", "IOPlatformExpertDevice"},
	}
	output, err := command.run(ctx)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "", fmt.Errorf("read macOS machine id: %w", err)
	}
	if err == nil {
		return parseDarwinPlatformUUID(string(output)), nil
	}
	return "", nil
}

type boundedCommand struct {
	timeout time.Duration
	name    string
	args    []string
}

func (c boundedCommand) run(ctx context.Context) ([]byte, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	output, err := exec.CommandContext(cmdCtx, c.name, c.args...).Output()
	if cmdCtx.Err() != nil {
		return nil, cmdCtx.Err()
	}
	return output, err
}

func parseDarwinPlatformUUID(output string) string {
	for line := range strings.SplitSeq(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, "IOPlatformUUID") {
			continue
		}
		parts := strings.Split(trimmed, "=")
		if len(parts) == 2 {
			return strings.Trim(strings.TrimSpace(parts[1]), `"`)
		}
	}
	return ""
}

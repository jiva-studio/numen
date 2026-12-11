package licensing

import (
	"context"
	"os"
	"runtime"
	"strings"
)

type machineIDSource struct {
	readPlatform func(context.Context) (string, error)
	readHostname func() (string, error)
}

func readMachineID(ctx context.Context) (string, error) {
	source := machineIDSource{
		readPlatform: readPlatformMachineID,
		readHostname: os.Hostname,
	}
	return source.read(ctx)
}

func (s machineIDSource) read(ctx context.Context) (string, error) {
	machineID, err := s.readPlatform(ctx)
	if err != nil {
		return "", err
	}
	if trimmed := strings.TrimSpace(machineID); trimmed != "" {
		return trimmed, nil
	}
	host, err := s.readHostname()
	if err != nil {
		host = ""
	}
	return strings.TrimSpace(host) + ":" + runtime.GOOS + ":" + runtime.GOARCH, nil
}

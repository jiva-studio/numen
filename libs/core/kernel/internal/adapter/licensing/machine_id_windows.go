//go:build windows

package licensing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsCryptographyKeyPath = `SOFTWARE\Microsoft\Cryptography`
	windowsMachineGUIDValue    = "MachineGuid"
)

type windowsRegistryKey interface {
	GetStringValue(name string) (val string, valtype uint32, err error)
	Close() error
}

type windowsMachineIDReader struct {
	openKey func() (windowsRegistryKey, error)
}

func readPlatformMachineID(ctx context.Context) (string, error) {
	reader := windowsMachineIDReader{openKey: openWindowsCryptographyKey}
	return reader.read(ctx)
}

func openWindowsCryptographyKey() (windowsRegistryKey, error) {
	return registry.OpenKey(
		registry.LOCAL_MACHINE,
		windowsCryptographyKeyPath,
		registry.QUERY_VALUE|registry.WOW64_64KEY,
	)
}

func (r windowsMachineIDReader) read(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("read Windows machine id: %w", err)
	}
	guid, err := r.readGUID()
	if err != nil {
		return "", fmt.Errorf("read Windows machine id: %w", err)
	}
	return guid, nil
}

func (r windowsMachineIDReader) readGUID() (string, error) {
	key, err := r.openKey()
	if err != nil {
		return "", err
	}
	value, _, readErr := key.GetStringValue(windowsMachineGUIDValue)
	closeErr := key.Close()
	if readErr != nil {
		return "", errors.Join(readErr, closeErr)
	}
	if closeErr != nil {
		return "", closeErr
	}
	return strings.TrimSpace(value), nil
}

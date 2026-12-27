package testsupport

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Folder is the folder of the plugin in the store of one vault: the content of its files by name.
type Folder map[string][]byte

func (f Folder) Read(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	content, isThere := f[name]
	if !isThere {
		return nil, host.ErrNotExist
	}
	return slices.Clone(content), nil
}

func (f Folder) Write(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f[name] = slices.Clone(content)
	return nil
}

// Package testsupport holds the vault stub of the tests of the plugin.
package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Vault keeps the text of files by path, records the paths of each scan and returns the errors it is given. Like every
// call to the host, a call with a canceled context returns the error of the context.
type Vault struct {
	Files     map[string]string
	Scans     [][]string
	ReadErr   error
	CreateErr error
	ScanErr   error
}

// Read returns the text of the file, ReadErr when it is set, and ErrNotExist for a path with no file.
func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.FileStat{}, err
	}
	if v.ReadErr != nil {
		return nil, domain.FileStat{}, v.ReadErr
	}
	content, isThere := v.Files[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{}, nil
}

// StatFile returns ErrNotExist for a path with no file.
func (v *Vault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return domain.FileStat{}, err
	}
	if _, isThere := v.Files[path]; !isThere {
		return domain.FileStat{}, host.ErrNotExist
	}
	return domain.FileStat{}, nil
}

// Create stores the file, also over one that is there, or returns CreateErr when it is set.
func (v *Vault) Create(ctx context.Context, path string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if v.CreateErr != nil {
		return v.CreateErr
	}
	v.Files[path] = string(content)
	return nil
}

// Scan records the paths and returns ScanErr.
func (v *Vault) Scan(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.Scans = append(v.Scans, paths)
	return v.ScanErr
}

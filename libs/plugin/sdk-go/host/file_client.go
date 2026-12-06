package host

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// FileClient calls HostFileService for the files of a vault, and HostVaultService for the lock of its
// writers and the files it lists as absent.
type FileClient struct {
	files  numenv1connect.HostFileServiceClient
	vaults numenv1connect.HostVaultServiceClient
	vault  string
}

var (
	_ FileReader = (*FileClient)(nil)
	_ FileWriter = (*FileClient)(nil)
)

// With returns the client for the vault with the given identity.
func (c *FileClient) With(id domain.VaultID) *FileClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func (c *FileClient) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	res, err := c.files.StatFile(ctx, request(c.vault, &v1.StatFileRequest{Path: path}))
	if err != nil {
		return domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.FileStat{}, err
	}
	return readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	res, err := c.files.ReadFile(ctx, request(c.vault, &v1.ReadFileRequest{Path: path}))
	if err != nil {
		return nil, domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, domain.FileStat{}, err
	}
	return res.Msg.GetContent(), readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) ReadRange(ctx context.Context, path string, start, length int) (FileRange, error) {
	size := int64(length)
	res, err := c.files.ReadFile(ctx, request(c.vault, &v1.ReadFileRequest{Path: path, Start: int64(start), Length: &size}))
	if err != nil {
		return FileRange{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return FileRange{}, err
	}
	return FileRange{Text: string(res.Msg.GetContent()), Start: int(res.Msg.GetStart()), Stat: readFileStat(res.Msg.GetStat())}, nil
}

func (c *FileClient) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	res, err := c.files.WriteFile(ctx, request(c.vault, &v1.WriteFileRequest{
		Path: path, Content: content, Baseline: writeFileStat(baseline),
	}))
	if err != nil {
		return domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.FileStat{}, err
	}
	return readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) Create(ctx context.Context, path string, content []byte) error {
	res, err := c.files.CreateFile(ctx, request(c.vault, &v1.CreateFileRequest{Path: path, Content: content}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}

func (c *FileClient) Lock(ctx context.Context) (func() error, error) {
	res, err := c.vaults.LockVault(ctx, request(c.vault, &v1.LockVaultRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	lock := res.Msg.GetLock()
	return func() error {
		if _, err := c.vaults.UnlockVault(context.WithoutCancel(ctx), request(c.vault, &v1.UnlockVaultRequest{Lock: lock})); err != nil {
			return fmt.Errorf("release vault lock: %w", err)
		}
		return nil
	}, nil
}

func (c *FileClient) Scan(ctx context.Context, paths []string) error {
	res, err := c.files.ScanFiles(ctx, request(c.vault, &v1.ScanFilesRequest{Paths: paths}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}

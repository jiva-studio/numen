// Package historyobjects keeps the contents of the history of the vaults as gzip files named by their SHA-256,
// under objects/<first two hex digits>/<the rest> of a folder beside the index database.
package historyobjects

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/fileclaim"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const claimInterval = 10 * time.Millisecond

// Objects is the folder of the contents.
type Objects struct {
	dir   string
	timer machineport.Timer
}

// New returns the contents kept under dir.
func New(dir string, timer machineport.Timer) *Objects {
	return &Objects{dir: dir, timer: timer}
}

// RunLocked holds the claim shared by every vault and process of the index. A caller takes any
// vault claim first, then this claim, and opens its index transactions inside run.
func (o *Objects) RunLocked(ctx context.Context, run func() error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(o.dir, 0o755); err != nil {
		return fmt.Errorf("open the history folder: %w", err)
	}
	path := filepath.Join(o.dir, "objects.claim")
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		release, claimErr := fileclaim.Acquire(path)
		if claimErr == nil {
			defer func() { err = errors.Join(err, release()) }()
			return run()
		}
		if !errors.Is(claimErr, vault.ErrClaimed) {
			return fmt.Errorf("claim the history contents: %w", claimErr)
		}
		if err := o.timer.Wait(ctx, claimInterval); err != nil {
			return err
		}
	}
}

// PutContent keeps the content and returns its hash. A content already kept is written once.
func (o *Objects) PutContent(ctx context.Context, content []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	hash := domain.HashContent(content)
	path := o.getPath(hash)
	if _, err := os.Stat(path); err == nil {
		return hash, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("keep content %s: %w", hash, err)
	}
	if err := writeGzip(path, content); err != nil {
		return "", fmt.Errorf("keep content %s: %w", hash, err)
	}
	return hash, nil
}

func writeGzip(path string, content []byte) (err error) {
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(temp.Name()))
		}
	}()
	zipped := gzip.NewWriter(temp)
	if _, err := zipped.Write(content); err != nil {
		return errors.Join(err, temp.Close())
	}
	if err := zipped.Close(); err != nil {
		return errors.Join(err, temp.Close())
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

// ReadContent returns the content with the hash. A content that is missing, torn, or does not match its hash
// returns history.ErrContentNotKept.
func (o *Objects) ReadContent(ctx context.Context, hash string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(hash) < 3 {
		return nil, fmt.Errorf("read content %q: %w", hash, historydomain.ErrContentNotKept)
	}
	raw, err := os.ReadFile(o.getPath(hash))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read content %s: %w", hash, historydomain.ErrContentNotKept)
	}
	if err != nil {
		return nil, fmt.Errorf("read content %s: %w", hash, err)
	}
	content, err := decompress(raw)
	if err != nil || domain.HashContent(content) != hash {
		return nil, fmt.Errorf("read content %s: %w", hash, historydomain.ErrContentNotKept)
	}
	return content, nil
}

func decompress(raw []byte) ([]byte, error) {
	zipped, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(zipped)
	return content, errors.Join(err, zipped.Close())
}

// ListContents returns every kept content with its size on disk and the time it was last written.
func (o *Objects) ListContents(ctx context.Context) ([]historydomain.StoredContent, error) {
	var contents []historydomain.StoredContent
	root := filepath.Join(o.dir, "objects")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		prefix := filepath.Base(filepath.Dir(path))
		contents = append(contents, historydomain.StoredContent{Hash: prefix + entry.Name(), Size: info.Size(), Time: info.ModTime()})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list kept contents: %w", err)
	}
	return contents, nil
}

// RemoveContent deletes the content with the hash. A content that is not there is removed already.
func (o *Objects) RemoveContent(ctx context.Context, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(hash) < 3 {
		return nil
	}
	if err := os.Remove(o.getPath(hash)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove content %s: %w", hash, err)
	}
	return nil
}

func (o *Objects) getPath(hash string) string {
	return filepath.Join(o.dir, "objects", hash[:2], hash[2:])
}

// GetContentSize returns the bytes the kept content takes on disk, and zero for one that is not kept.
func (o *Objects) GetContentSize(ctx context.Context, hash string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(hash) < 3 {
		return 0, nil
	}
	info, err := os.Stat(o.getPath(hash))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("size the content %s: %w", hash, err)
	}
	return info.Size(), nil
}

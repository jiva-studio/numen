package provision

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

func (p *FileProvisioner) getCachedFile(req manifest.DependencyRequirement, dir, pin string) (plugin.ResolvedDependency, bool) {
	if pin != "" {
		return readCachedDependency(req, dir, pin)
	}
	_, sum, err := readReadyMarker(dir)
	digest, errDigest := hex.DecodeString(sum)
	if err != nil || errDigest != nil || len(digest) != sha256.Size {
		return plugin.ResolvedDependency{}, false
	}
	return readCachedDependency(req, p.getModelContentDir(sum), sum)
}

func (p *FileProvisioner) getModelContentDir(sum string) string {
	return getDependencyDir(p.cfg.Dir, string(manifest.DependencyKindModel), sum, "")
}

func (p *FileProvisioner) storeModelFile(ctx context.Context, req manifest.DependencyRequirement, source, primary, sum string) (_ plugin.ResolvedDependency, err error) {
	dir := p.getModelContentDir(sum)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return plugin.ResolvedDependency{}, err
	}
	release, err := lockFile(ctx, dir+".lock")
	if err != nil {
		return plugin.ResolvedDependency{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	resolved, err := installContent(ctx, req, dir, primary, sum)
	if err != nil {
		return plugin.ResolvedDependency{}, err
	}
	if err := writeReadyMarker(ctx, source, filepath.Base(resolved.PrimaryPath), sum); err != nil {
		return plugin.ResolvedDependency{}, err
	}
	return resolved, nil
}

func installContent(ctx context.Context, req manifest.DependencyRequirement, dir, primary, sum string) (plugin.ResolvedDependency, error) {
	if resolved, exists := readCachedDependency(req, dir, sum); exists {
		return resolved, os.Remove(primary)
	}
	dest := filepath.Join(dir, filepath.Base(primary))
	if err := os.Rename(primary, dest); err != nil {
		return plugin.ResolvedDependency{}, err
	}
	if err := writeReadyMarker(ctx, dir, filepath.Base(dest), sum); err != nil {
		return plugin.ResolvedDependency{}, err
	}
	return newResolvedDependency(req, dir, dest), nil
}

// packedSuffix ends the name of a model that is served compressed and stored unpacked.
const packedSuffix = ".gz"

func isPackedModel(req manifest.DependencyRequirement, name string) bool {
	return req.Kind == manifest.DependencyKindModel && strings.HasSuffix(name, packedSuffix) && !strings.HasSuffix(name, ".tar"+packedSuffix)
}

var errBadPacking = errors.New("the packed model cannot be read")

func (p *FileProvisioner) unpackModel(ctx context.Context, packed string) (string, error) {
	model, err := p.writeUnpackedModel(ctx, packed)
	if err == nil || errors.Is(err, errBadPacking) {
		return model, errors.Join(err, os.Remove(packed))
	}
	// The download is whole: as a partial one it is checked and used by the next try, and nothing is loaded again.
	return "", errors.Join(err, os.Rename(packed, filepath.Join(filepath.Dir(packed), tempPrefix+uuid.NewString())))
}

func (p *FileProvisioner) writeUnpackedModel(ctx context.Context, packed string) (_ string, err error) {
	file, err := os.Open(packed)
	if err != nil {
		return "", err
	}
	defer closeAndJoin(&err, file)
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		return "", fmt.Errorf("%s: %w: %w", packed, errBadPacking, err)
	}
	dir, name := filepath.Split(strings.TrimSuffix(packed, packedSuffix))
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer closeAndJoin(&err, root)
	if _, err := atomicfile.Replace(ctx, root, name, packedReader{newLimitReader(unpacked, p.cfg.MaxBytes)}, 0o644); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", packed, err)
	}
	return filepath.Join(dir, name), nil
}

// packedReader marks the failures to read the packed model, so that they differ from those to write the unpacked one.
type packedReader struct{ from io.Reader }

func (r packedReader) Read(into []byte) (int, error) {
	count, err := r.from.Read(into)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", errBadPacking, err)
	}
	return count, err
}

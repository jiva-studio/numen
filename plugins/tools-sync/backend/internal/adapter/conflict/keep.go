package conflict

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"golang.org/x/text/unicode/norm"
)

// Resolve keeps the local bytes of the file in a copy next to it, then writes the head over the file.
// The host has no call that copies a file, so the bytes pass through memory once.
func (r *Resolver) Resolve(ctx context.Context, in ports.ConflictInput) (ports.ConflictOutcome, error) {
	none := ports.ConflictOutcome{Applied: nil, Copy: ""}
	files := r.deps.Host.GetFiles(in.Vault)
	content, _, err := files.Read(ctx, in.Path)
	if err != nil {
		return none, fmt.Errorf("read the local file: %w", err)
	}
	copyPath, isMade, err := findCopy(ctx, files, in.Path, in.Day, note.Hash(content))
	if err != nil {
		return none, err
	}
	if !isMade {
		if err := files.Create(ctx, copyPath, content); err != nil {
			return none, fmt.Errorf("write the copy: %w", err)
		}
	}
	if err := in.Head.Replace(ctx, in.Local.Stat); err != nil {
		return none, err
	}
	return ports.ConflictOutcome{Applied: []string{in.Path, copyPath}, Copy: copyPath}, nil
}

func findCopy(ctx context.Context, files ports.Files, filePath string, day time.Time, hash string) (string, bool, error) {
	for number := 1; ; number++ {
		name := note.GetConflictCopyPath(filePath, day, number)
		if name == norm.NFC.String(filePath) {
			continue
		}
		stat, err := files.StatFile(ctx, name)
		if errors.Is(err, host.ErrNotExist) {
			return name, false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("look for the copy: %w", err)
		}
		if stat.Hash == hash {
			return name, true, nil
		}
	}
}

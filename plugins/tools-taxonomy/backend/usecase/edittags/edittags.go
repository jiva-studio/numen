// Package edittags adds tags to and removes tags from the frontmatter key tags of notes, each note written through
// the host against the fingerprint it had when it was read.
package edittags

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
)

// MaxNotes is the most notes one Add changes.
const MaxNotes = 50

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Frontmatter reads the frontmatter of the notes of a vault.
type Frontmatter interface {
	ReadFrontmatter(ctx context.Context, q host.FrontmatterQuery) (host.FrontmatterPage, error)
}

// PropertyWriter writes the frontmatter of the notes of a vault.
type PropertyWriter interface {
	WriteFrontmatter(ctx context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error)
}

// Vault is what the use case reads the tags of notes from and writes them to.
type Vault struct {
	Frontmatter Frontmatter
	Properties  PropertyWriter
}

// Change is the tags to add to or remove from the note at Path, and the fingerprint the note had when it was read:
// the SHA-256 of its content in lowercase hex.
type Change struct {
	Path        string
	Fingerprint string
	Tags        []string
}

// Result is the outcome for one note: the tags it has after the call and its fingerprint, or the error that left it
// unchanged.
type Result struct {
	Path        string
	Tags        []string
	Fingerprint string
	Err         error
}

// UseCase adds and removes the tags of the notes of the vaults open returns.
type UseCase struct {
	open func(id domain.VaultID) Vault
}

// New returns the use case over the vaults open returns.
func New(open func(id domain.VaultID) Vault) *UseCase {
	return &UseCase{open: open}
}

// Add appends the tags of each change that its note does not have, in the order given, and returns one Result for
// each change, in order. A change that is invalid, names no note or is stale gets an error in its Result and does
// not stop the others. It accepts at most MaxNotes changes.
func (u *UseCase) Add(ctx context.Context, id domain.VaultID, changes []Change) ([]Result, error) {
	if len(changes) == 0 {
		return nil, errors.New("notes is required")
	}
	if len(changes) > MaxNotes {
		return nil, fmt.Errorf("%d notes is more than %d", len(changes), MaxNotes)
	}
	return u.apply(ctx, id, changes, func(current, given []string) ([]string, error) {
		return tags.Add(current, given), nil
	})
}

// Remove removes the tags of the change from its note. A tag the note does not have is an error that names it, and
// the note is left unchanged. A tag nested under a removed tag stays.
func (u *UseCase) Remove(ctx context.Context, id domain.VaultID, change Change) (Result, error) {
	results, err := u.apply(ctx, id, []Change{change}, func(current, given []string) ([]string, error) {
		kept, missing := tags.Remove(current, given)
		if len(missing) > 0 {
			return nil, fmt.Errorf("%s has no tag %s", change.Path, strings.Join(missing, ", "))
		}
		return kept, nil
	})
	if err != nil {
		return Result{}, err
	}
	return results[0], results[0].Err
}

// pending is a change that passed its checks and the write that makes it.
type pending struct {
	index int
	write host.FrontmatterWrite
}

func (u *UseCase) apply(
	ctx context.Context, id domain.VaultID, changes []Change, edit func(current, given []string) ([]string, error),
) ([]Result, error) {
	vault := u.open(id)
	current, err := readTags(ctx, vault.Frontmatter, changes)
	if err != nil {
		return nil, err
	}
	results := make([]Result, len(changes))
	var writes []pending
	for i, change := range changes {
		results[i] = Result{Path: change.Path, Tags: nil, Fingerprint: "", Err: nil}
		write, next, err := createWrite(change, current, edit)
		if err != nil {
			results[i].Err = err
			continue
		}
		results[i].Tags = next
		writes = append(writes, pending{index: i, write: write})
	}
	if len(writes) == 0 {
		return results, nil
	}
	if err := writeTags(ctx, vault.Properties, writes, results); err != nil {
		return nil, err
	}
	return results, nil
}

func createWrite(
	change Change, current map[string][]string, edit func(current, given []string) ([]string, error),
) (host.FrontmatterWrite, []string, error) {
	baseline, err := readBaseline(change)
	if err != nil {
		return host.FrontmatterWrite{}, nil, err
	}
	have, isNote := current[change.Path]
	if !isNote {
		return host.FrontmatterWrite{}, nil, fmt.Errorf("%s is not a note of the vault", change.Path)
	}
	next, err := edit(have, change.Tags)
	if err != nil {
		return host.FrontmatterWrite{}, nil, err
	}
	var value any
	if len(next) > 0 {
		value = next
	}
	write := host.FrontmatterWrite{Path: change.Path, Values: map[string]any{tags.FrontmatterKey: value}, Baseline: baseline}
	return write, next, nil
}

func readBaseline(change Change) (domain.FileStat, error) {
	if strings.TrimSpace(change.Path) == "" {
		return domain.FileStat{}, errors.New("path is required")
	}
	if !hasTag(change.Tags) {
		return domain.FileStat{}, fmt.Errorf("%s: tags is required", change.Path)
	}
	if change.Fingerprint == "" {
		return domain.FileStat{}, fmt.Errorf("%s: fingerprint is required", change.Path)
	}
	if !hashPattern.MatchString(change.Fingerprint) {
		return domain.FileStat{}, fmt.Errorf("%s: invalid fingerprint format: %q", change.Path, change.Fingerprint)
	}
	return domain.FileStat{Path: change.Path, Hash: change.Fingerprint}, nil
}

func hasTag(list []string) bool {
	for _, tag := range list {
		if tags.Clean(tag) != "" {
			return true
		}
	}
	return false
}

func readTags(ctx context.Context, frontmatter Frontmatter, changes []Change) (map[string][]string, error) {
	paths := make([]string, 0, len(changes))
	for _, change := range changes {
		paths = append(paths, change.Path)
	}
	page, err := frontmatter.ReadFrontmatter(ctx, host.FrontmatterQuery{Paths: paths, Keys: []string{tags.FrontmatterKey}, PageSize: 0, PageToken: ""})
	if err != nil {
		return nil, fmt.Errorf("read the tags of the notes: %w", err)
	}
	found := make(map[string][]string, len(page.Notes))
	for _, note := range page.Notes {
		found[note.Path] = tags.Parse(note.Values[tags.FrontmatterKey])
	}
	return found, nil
}

func writeTags(ctx context.Context, writer PropertyWriter, writes []pending, results []Result) error {
	batch := make([]host.FrontmatterWrite, len(writes))
	for i, one := range writes {
		batch[i] = one.write
	}
	outcomes, err := writer.WriteFrontmatter(ctx, batch)
	if err != nil {
		return fmt.Errorf("write the tags of %d notes: %w", len(batch), err)
	}
	if len(outcomes) != len(batch) {
		return fmt.Errorf("write the tags of %d notes: the host answered for %d", len(batch), len(outcomes))
	}
	for n, outcome := range outcomes {
		result := &results[writes[n].index]
		if outcome.Err != nil {
			result.Tags, result.Err = nil, describeWriteError(result.Path, outcome.Err)
			continue
		}
		result.Fingerprint = outcome.Stat.Hash
	}
	return nil
}

func describeWriteError(path string, err error) error {
	if errors.Is(err, host.ErrStale) {
		return fmt.Errorf("%s changed since note_read returned the fingerprint; read it again: %w", path, err)
	}
	return err
}

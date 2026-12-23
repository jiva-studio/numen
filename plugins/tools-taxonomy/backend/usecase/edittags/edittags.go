// Package edittags adds, removes and renames tags in the frontmatter key tags of notes. Each note is read, and written
// through the host against the state that read returned.
package edittags

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
)

// MaxNotes is the most notes one Add changes.
const MaxNotes = 50

// writeLimit is the most notes one call to the host writes.
const writeLimit = 1000

// Reader returns the tags of every note of a vault that has tags, by path.
type Reader interface {
	GetMap(ctx context.Context, id domain.VaultID) (map[string][]string, error)
}

// FileReader reads the content of a file of a vault and its state.
type FileReader interface {
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
}

// PropertyWriter writes the frontmatter of the notes of a vault.
type PropertyWriter interface {
	WriteFrontmatter(ctx context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error)
}

// Vault is what the use case reads the tags of notes from and writes them to.
type Vault struct {
	Files      FileReader
	Properties PropertyWriter
}

// Change is the tags to add to or remove from the note at Path.
type Change struct {
	Path string
	Tags []string
}

// Result is the outcome for one note: the tags it has after the call and its fingerprint, the SHA-256 of its
// content in lowercase hex, or the error that left it unchanged.
type Result struct {
	Path        string
	Tags        []string
	Fingerprint string
	Err         error
}

// RenameResult is the outcome of a rename in a vault: the number of notes changed, whether to was another tag of the
// vault before it, and one Result with an error for each note that could not be written, in path order.
type RenameResult struct {
	ChangedCount int
	IsMerged     bool
	Failures     []Result
}

// UseCase adds, removes and renames the tags of the notes of the vaults open returns.
type UseCase struct {
	reader Reader
	open   func(id domain.VaultID) Vault
}

// New returns the use case over the tags reader gives and the vaults open returns.
func New(reader Reader, open func(id domain.VaultID) Vault) *UseCase {
	return &UseCase{reader: reader, open: open}
}

// Add appends the tags of each change that its note does not have, in the order given, and returns one Result for
// each change, in order. A change that is invalid, names no note or whose note changes between its read and its
// write gets an error in its Result and does not stop the others; so does a change with a tag its note has in another
// spelling. A note that has every tag of its change is not written. It accepts at most MaxNotes changes.
func (u *UseCase) Add(ctx context.Context, id domain.VaultID, changes []Change) ([]Result, error) {
	if len(changes) == 0 {
		return nil, errors.New("notes is required")
	}
	if len(changes) > MaxNotes {
		return nil, fmt.Errorf("%d notes is more than %d", len(changes), MaxNotes)
	}
	return u.apply(ctx, id, changes, func(current, given []string) ([]string, error) {
		next, conflicting := tags.Add(current, given)
		if len(conflicting) > 0 {
			return nil, fmt.Errorf("the note has %s in another spelling; tag_rename changes the spelling of a tag", strings.Join(conflicting, ", "))
		}
		return next, nil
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

// Rename renames the tag from to to, with the tags nested under it, in every note of the vault that has any of them.
// An empty name and a tag no note has are errors. A note that cannot be written does not stop the others, and a note
// that has the new name already is not written.
func (u *UseCase) Rename(ctx context.Context, id domain.VaultID, from, to string) (RenameResult, error) {
	from, to = tags.Clean(from), tags.Clean(to)
	if from == "" {
		return RenameResult{}, errors.New("from is required")
	}
	if to == "" {
		return RenameResult{}, errors.New("to is required")
	}
	notes, err := u.reader.GetMap(ctx, id)
	if err != nil {
		return RenameResult{}, fmt.Errorf("read the tags of the notes: %w", err)
	}
	paths := listTaggedPaths(notes, from)
	if len(paths) == 0 {
		return RenameResult{}, fmt.Errorf("no note has the tag %s", from)
	}
	vault := u.open(id)
	result := RenameResult{ChangedCount: 0, IsMerged: hasOtherTag(notes, from, to), Failures: nil}
	for batch := range slices.Chunk(paths, writeLimit) {
		changedCount, failures := renameNotes(ctx, vault, batch, from, to)
		result.ChangedCount += changedCount
		result.Failures = append(result.Failures, failures...)
	}
	return result, nil
}

func listTaggedPaths(notes map[string][]string, parent string) []string {
	var paths []string
	for _, notePath := range slices.Sorted(maps.Keys(notes)) {
		if slices.ContainsFunc(notes[notePath], func(tag string) bool { return tags.IsUnder(tag, parent) }) {
			paths = append(paths, notePath)
		}
	}
	return paths
}

func hasOtherTag(notes map[string][]string, from, to string) bool {
	for _, list := range notes {
		if slices.ContainsFunc(list, func(tag string) bool { return tags.IsUnder(tag, to) && !tags.IsUnder(tag, from) }) {
			return true
		}
	}
	return false
}

func renameNotes(ctx context.Context, vault Vault, paths []string, from, to string) (changedCount int, failures []Result) {
	results := make([]Result, len(paths))
	var writes []pending
	for i, notePath := range paths {
		results[i] = Result{Path: notePath, Tags: nil, Fingerprint: "", Err: nil}
		current, baseline, err := readTags(ctx, vault.Files, notePath)
		if err != nil {
			results[i].Err = err
			continue
		}
		if next := tags.Rename(current, from, to); !slices.Equal(next, current) {
			writes = append(writes, pending{index: i, write: createWrite(notePath, next, baseline)})
		}
	}
	if err := writeTags(ctx, vault.Properties, writes, results); err != nil {
		for _, one := range writes {
			results[one.index].Err = err
		}
	}
	for _, one := range writes {
		if results[one.index].Err == nil {
			changedCount++
		}
	}
	return changedCount, slices.DeleteFunc(results, func(one Result) bool { return one.Err == nil })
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
	results := make([]Result, len(changes))
	var writes []pending
	for i, change := range changes {
		results[i] = Result{Path: change.Path, Tags: nil, Fingerprint: "", Err: nil}
		if err := checkChange(change); err != nil {
			results[i].Err = err
			continue
		}
		current, baseline, err := readTags(ctx, vault.Files, change.Path)
		if err != nil {
			results[i].Err = err
			continue
		}
		next, err := edit(current, change.Tags)
		if err != nil {
			results[i].Err = err
			continue
		}
		results[i].Tags, results[i].Fingerprint = next, baseline.Hash
		if !slices.Equal(next, current) {
			writes = append(writes, pending{index: i, write: createWrite(change.Path, next, baseline)})
		}
	}
	if err := writeTags(ctx, vault.Properties, writes, results); err != nil {
		return nil, err
	}
	return results, nil
}

func createWrite(notePath string, list []string, baseline domain.FileStat) host.FrontmatterWrite {
	var value any
	if len(list) > 0 {
		value = list
	}
	return host.FrontmatterWrite{Path: notePath, Values: map[string]any{tags.FrontmatterKey: value}, Baseline: baseline}
}

func checkChange(change Change) error {
	if strings.TrimSpace(change.Path) == "" {
		return errors.New("path is required")
	}
	if !hasTag(change.Tags) {
		return fmt.Errorf("%s: tags is required", change.Path)
	}
	if !strings.EqualFold(path.Ext(change.Path), domain.NoteExtension) {
		return fmt.Errorf("%s is not a note", change.Path)
	}
	return nil
}

func hasTag(list []string) bool {
	for _, tag := range list {
		if tags.Clean(tag) != "" {
			return true
		}
	}
	return false
}

func readTags(ctx context.Context, files FileReader, notePath string) ([]string, domain.FileStat, error) {
	content, stat, err := files.Read(ctx, notePath)
	if errors.Is(err, host.ErrNotExist) {
		return nil, domain.FileStat{}, fmt.Errorf("%s does not exist: %w", notePath, err)
	}
	if err != nil {
		return nil, domain.FileStat{}, fmt.Errorf("%s cannot be read: %w", notePath, err)
	}
	note := markdown.Parse(stat, content)
	if note.FrontmatterErr != "" {
		return nil, domain.FileStat{}, fmt.Errorf("%s has a frontmatter that cannot be read: %s", notePath, note.FrontmatterErr)
	}
	return tags.Parse(note.Frontmatter[tags.FrontmatterKey]), stat, nil
}

func writeTags(ctx context.Context, writer PropertyWriter, writes []pending, results []Result) error {
	if len(writes) == 0 {
		return nil
	}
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
			result.Tags, result.Fingerprint, result.Err = nil, "", describeWriteError(result.Path, outcome.Err)
			continue
		}
		result.Fingerprint = outcome.Stat.Hash
	}
	return nil
}

func describeWriteError(notePath string, err error) error {
	if errors.Is(err, host.ErrStale) {
		return fmt.Errorf("%s changed while its tags were written; it is unchanged, call again: %w", notePath, err)
	}
	return err
}

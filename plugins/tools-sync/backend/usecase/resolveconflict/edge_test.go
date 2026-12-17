package resolveconflict_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
)

// edgeHost is the host of the setup with the reads, the placements and the staging of the copy watched, and with the
// failures and the changes of the local file a test sets.
type edgeHost struct {
	ports.Host
	mu       sync.Mutex
	readErr  error
	writeErr error
	addErr   error
	change   func(read *host.ByteRange)
	lengths  []int64
	places   int
	stats    []string
	deadline time.Duration
}

func newEdgeSetup(t *testing.T) (*setup, *edgeHost) {
	t.Helper()
	s := newSetup(t)
	edge := &edgeHost{Host: s.host}
	s.res = resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: edge})
	return s, edge
}

func (h *edgeHost) GetFiles(id domain.VaultID) ports.Files {
	return edgeFiles{Files: h.Host.GetFiles(id), host: h}
}

func (h *edgeHost) GetTransfers(id domain.VaultID) ports.Transfers {
	return edgeTransfers{Transfers: h.Host.GetTransfers(id), host: h}
}

func (h *edgeHost) Store(id domain.VaultID) ports.Store {
	return edgeStore{Store: h.Host.Store(id), host: h}
}

type edgeFiles struct {
	ports.Files
	host *edgeHost
}

func (f edgeFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	f.host.mu.Lock()
	f.host.stats = append(f.host.stats, path)
	f.host.mu.Unlock()
	return f.Files.StatFile(ctx, path)
}

type edgeTransfers struct {
	ports.Transfers
	host *edgeHost
}

func (t edgeTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	t.host.mu.Lock()
	t.host.lengths = append(t.host.lengths, length)
	readErr, change := t.host.readErr, t.host.change
	t.host.mu.Unlock()
	if readErr != nil {
		return host.ByteRange{}, readErr
	}
	read, err := t.Transfers.ReadBytes(ctx, path, start, length)
	if err == nil && change != nil {
		change(&read)
	}
	return read, err
}

func (t edgeTransfers) PlaceFile(ctx context.Context, name, path, expectedHash string, baseline *domain.FileStat) (domain.FileStat, error) {
	t.host.mu.Lock()
	t.host.places++
	t.host.mu.Unlock()
	return t.Transfers.PlaceFile(ctx, name, path, expectedHash, baseline)
}

type edgeStore struct {
	ports.Store
	host *edgeHost
}

func (s edgeStore) Write(ctx context.Context, name string, content []byte) error {
	if s.host.writeErr != nil {
		return s.host.writeErr
	}
	return s.Store.Write(ctx, name, content)
}

func (s edgeStore) Append(ctx context.Context, name string, content []byte) error {
	if s.host.addErr != nil {
		return s.host.addErr
	}
	return s.Store.Append(ctx, name, content)
}

func (s edgeStore) Delete(ctx context.Context, name string) error {
	if at, isSet := ctx.Deadline(); isSet {
		s.host.mu.Lock()
		s.host.deadline = time.Until(at)
		s.host.mu.Unlock()
	}
	return s.Store.Delete(ctx, name)
}

// assertKept fails unless the note holds its local text, the head was not written and no copy was made.
func (s *setup) assertKept(t *testing.T, path, local string, replaced int) {
	t.Helper()
	if got, _ := s.text(path); got != local || replaced != 0 {
		t.Errorf("note = %q after %d replacements, want the local %q untouched", got, replaced, local)
	}
	if got, ok := s.text(listCopy); ok {
		t.Errorf("copy = %q, want none", got)
	}
}

func TestResolve_KeepsTheConflictWhenTheLocalFileChangesUnderTheSameBytes(t *testing.T) {
	for name, change := range map[string]func(stat *domain.FileStat){
		"hash":     func(stat *domain.FileStat) { stat.Hash = "edited elsewhere" },
		"size":     func(stat *domain.FileStat) { stat.Size++ },
		"mod time": func(stat *domain.FileStat) { stat.ModTime = stat.ModTime.Add(time.Second) },
	} {
		t.Run(name, func(t *testing.T) {
			s, edge := newEdgeSetup(t)
			s.root.WriteFile(list, "eggs")
			edge.change = func(read *host.ByteRange) { change(&read.Stat) }
			var replaced int

			_, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

			if !errors.Is(err, resolveconflict.ErrFileChanged) {
				t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
			}
			s.assertKept(t, list, "eggs", replaced)
			if edge.places != 0 {
				t.Errorf("the copy was placed %d times, want never", edge.places)
			}
		})
	}
}

func TestResolve_KeepsTheConflictWhenTheLocalFileReadsEmpty(t *testing.T) {
	s, edge := newEdgeSetup(t)
	s.root.WriteFile(list, "e")
	edge.change = func(read *host.ByteRange) { read.Content = []byte{} }
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

	if !errors.Is(err, resolveconflict.ErrFileChanged) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
	}
	s.assertKept(t, list, "e", replaced)
	if edge.places != 0 {
		t.Errorf("the copy was placed %d times, want never", edge.places)
	}
}

func TestResolve_KeepsAnEmptyNoteInAnEmptyCopyAfterOneRead(t *testing.T) {
	s, edge := newEdgeSetup(t)
	s.root.WriteFile(list, "")

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, ok := s.text(listCopy); !ok || got != "" || outcome.Copy != listCopy {
		t.Errorf("copy = %q (there: %v) at %q, want an empty copy at %q", got, ok, outcome.Copy, listCopy)
	}
	if !slices.Equal(edge.lengths, []int64{1}) {
		t.Errorf("reads asked for %v bytes, want one read of 1", edge.lengths)
	}
}

func TestResolve_KeepsTheConflictWhenAnEmptyNoteIsGoneBeforeItIsCopied(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "")
	var replaced int
	in := s.input(t, list, "bread", &replaced)
	s.root.Remove(list)

	if _, err := s.res.Execute(t.Context(), in); err == nil {
		t.Fatal("error = nil, want the error of the read")
	}
	if got, ok := s.text(listCopy); ok || replaced != 0 {
		t.Errorf("copy = %q (there: %v) after %d replacements, want no copy and no head", got, ok, replaced)
	}
}

func TestResolve_ReadsTheLastRangeOfALargeFileForWhatIsLeft(t *testing.T) {
	s, edge := newEdgeSetup(t)
	local := strings.Repeat("x", host.MaxReadBytes+10)
	s.root.WriteFile(pdf, local)

	if _, err := s.res.Execute(t.Context(), s.input(t, pdf, "edited there", new(int))); err != nil {
		t.Fatal(err)
	}
	if want := []int64{host.MaxReadBytes, 10}; !slices.Equal(edge.lengths, want) {
		t.Errorf("reads asked for %v bytes, want %v", edge.lengths, want)
	}
	if got, _ := s.text("Papers/Report (conflict 2026-11-23).pdf"); got != local {
		t.Errorf("copy holds %d bytes, want the %d local bytes", len(got), len(local))
	}
}

func TestResolve_ReturnsTheErrorOfStagingTheCopyAndDeletesItWithTenSecondsLeft(t *testing.T) {
	failed := errors.New("the host refuses the store")
	for name, fail := range map[string]func(edge *edgeHost){
		"read":   func(edge *edgeHost) { edge.readErr = failed },
		"write":  func(edge *edgeHost) { edge.writeErr = failed },
		"append": func(edge *edgeHost) { edge.addErr = failed },
	} {
		t.Run(name, func(t *testing.T) {
			s, edge := newEdgeSetup(t)
			s.root.WriteFile(list, "eggs")
			fail(edge)
			var replaced int
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			_, err := s.res.Execute(ctx, s.input(t, list, "bread", &replaced))

			if !errors.Is(err, failed) {
				t.Errorf("error = %v, want %v", err, failed)
			}
			s.assertKept(t, list, "eggs", replaced)
			if edge.deadline <= 9*time.Second || edge.deadline > 10*time.Second {
				t.Errorf("the staged copy was deleted with %v left, want ten seconds", edge.deadline)
			}
		})
	}
}

func TestResolve_ReturnsTheErrorOfLookingForTheCopy(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.Refuse(listCopy, host.ErrStale)
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

	if !errors.Is(err, host.ErrStale) || outcome.Copy != "" || outcome.Applied != nil {
		t.Errorf("Execute() = (%+v, %v), want no outcome and %v", outcome, err, host.ErrStale)
	}
	if got, _ := s.text(list); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replacements, want the local eggs untouched", got, replaced)
	}
}

func TestResolve_TriesAHundredCopyNamesBeforeItGivesUp(t *testing.T) {
	s, edge := newEdgeSetup(t)
	s.root.WriteFile(list, "eggs")
	in := s.input(t, list, "bread", new(int))
	edge.stats = nil
	edge.Host = refusingHost{Host: s.host, note: list}

	_, err := s.res.Execute(t.Context(), in)

	if !errors.Is(err, resolveconflict.ErrNoFreeName) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrNoFreeName)
	}
	if len(edge.stats) != 100 || edge.stats[99] != "Shopping list (conflict 2026-11-23 100).md" {
		t.Errorf("tried %d names ending with %q, want the copies 1 to 100", len(edge.stats), edge.stats[len(edge.stats)-1])
	}
}

func TestResolve_NumbersTheCopyWhenAFolderIsAtTheNameOfTheCopy(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.Refuse(listCopy, host.ErrIsFolder)

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.text(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
		t.Errorf("copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
	}
}

func TestResolve_SkipsACopyNameCutToAnEndThatDoesNotSync(t *testing.T) {
	s := newSetup(t)
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 9) + strings.Repeat("d", 82)
	filePath := folder + "/a.tmpz"
	s.root.WriteFile(filePath, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(t, filePath, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if want := folder + "/ (conflict 2026-11-23 2).t"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", strings.TrimPrefix(outcome.Copy, folder), strings.TrimPrefix(want, folder))
	}
	if got, _ := s.text(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local eggs", got)
	}
}

func TestResolve_KeepsTheConflictWhenTheBytesChangeUnderTheSameStat(t *testing.T) {
	s, edge := newEdgeSetup(t)
	s.root.WriteFile(list, "eggs")
	edge.change = func(read *host.ByteRange) { read.Content = []byte("milk") }
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

	if !errors.Is(err, resolveconflict.ErrFileChanged) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
	}
	s.assertKept(t, list, "eggs", replaced)
}

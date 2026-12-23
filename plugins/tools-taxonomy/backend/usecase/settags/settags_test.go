package settags_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/adapter/storefile"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/settags"
)

const (
	vaultID = domain.VaultID("garden")
	quay    = "notes/Quay.md"
	dock    = "notes/Dock.md"
	pier    = "notes/Pier.md"
)

// vaultTags reads the tags of the notes of a vault as the host holds them now.
type vaultTags struct {
	vault *hosttest.Vault
}

func (r vaultTags) GetMap(ctx context.Context, _ domain.VaultID) (map[string][]string, error) {
	page, err := r.vault.ReadFrontmatter(ctx, host.FrontmatterQuery{Keys: []string{tags.FrontmatterKey}})
	if err != nil {
		return nil, err
	}
	found := map[string][]string{}
	for _, note := range page.Notes {
		if list := tags.Parse(note.Values[tags.FrontmatterKey]); len(list) > 0 {
			found[note.Path] = list
		}
	}
	return found, nil
}

type scene struct {
	vault   *hosttest.Vault
	useCase *settags.UseCase
}

func newScene(files map[string]string) *scene {
	v := hosttest.New(string(vaultID))
	for path, content := range files {
		v.WriteFile(path, content)
	}
	s := &scene{vault: v}
	s.restart()
	return s
}

func (s *scene) restart() {
	s.useCase = newUseCase(vaultTags{vault: s.vault}, func(id domain.VaultID) settags.Vault {
		return settags.Vault{Properties: s.vault.With(id), Store: s.vault.Store()}
	})
}

func (s *scene) execute(t *testing.T, paths, toggles []string) []settags.Result {
	t.Helper()
	results, err := s.useCase.Execute(t.Context(), vaultID, paths, toggles)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

func (s *scene) getTags(t *testing.T, path string) []string {
	t.Helper()
	page, err := s.vault.ReadFrontmatter(t.Context(), host.FrontmatterQuery{Paths: []string{path}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Notes) != 1 {
		t.Fatalf("the vault holds %d notes at %s, want one", len(page.Notes), path)
	}
	return tags.Parse(page.Notes[0].Values[tags.FrontmatterKey])
}

func (s *scene) getRecent(t *testing.T) []string {
	t.Helper()
	recent, err := s.useCase.ListRecent(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	return recent
}

func note(frontmatter, body string) string {
	if frontmatter == "" {
		return body + "\n"
	}
	return "---\n" + frontmatter + "\n---\n" + body + "\n"
}

func TestExecuteWritesTheToggledTagsToANoteWithNone(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})

	results := s.execute(t, []string{pier}, []string{"Port", "Sea"})

	if len(results) != 1 || results[0].Path != pier || results[0].Err != nil || !slices.Equal(results[0].Tags, []string{"Port", "Sea"}) {
		t.Errorf("results = %+v, want the tags Port and Sea written to %s", results, pier)
	}
	if got := s.getTags(t, pier); !slices.Equal(got, []string{"Port", "Sea"}) {
		t.Errorf("the note has the tags %q, want Port and Sea", got)
	}
	if content, _ := s.vault.ReadContent(pier); !strings.Contains(content, "The pier.") {
		t.Errorf("the note is %q, want its body kept", content)
	}
}

func TestExecuteClearsOneOfSeveralTagsAndKeepsTheOthersInOrder(t *testing.T) {
	s := newScene(map[string]string{dock: note("tags: [Port, Sea, Quay]", "The dock.")})

	results := s.execute(t, []string{dock}, []string{"Sea"})

	if got := s.getTags(t, dock); !slices.Equal(got, []string{"Port", "Quay"}) {
		t.Errorf("the note has the tags %q, want Port and Quay", got)
	}
	if len(results) != 1 || !slices.Equal(results[0].Tags, []string{"Port", "Quay"}) {
		t.Errorf("results = %+v, want the tags the note has now", results)
	}
}

func TestExecuteSetsOneTagAndClearsAnotherInOneCall(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port, Sea]", "The quay.")})

	s.execute(t, []string{quay}, []string{"Port", "Wharf"})

	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Sea", "Wharf"}) {
		t.Errorf("the note has the tags %q, want Sea and Wharf", got)
	}
}

func TestExecuteClearsATagInAnotherSpelling(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Projects/Web, Sea]", "The quay.")})

	s.execute(t, []string{quay}, []string{"projects/web"})

	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("the note has the tags %q, want Sea alone", got)
	}
}

func TestExecuteRemovesTheKeyWhenNoTagIsLeftAndKeepsTheOtherKeysAndTheBody(t *testing.T) {
	s := newScene(map[string]string{quay: note("type: place\ntags: [Port]", "The quay.")})

	results := s.execute(t, []string{quay}, []string{"Port"})

	page, err := s.vault.ReadFrontmatter(t.Context(), host.FrontmatterQuery{Paths: []string{quay}})
	if err != nil {
		t.Fatal(err)
	}
	if _, hasTags := page.Notes[0].Values[tags.FrontmatterKey]; hasTags || page.Notes[0].Values["type"] != "place" {
		t.Errorf("the frontmatter is %v, want type kept and tags removed", page.Notes[0].Values)
	}
	if content, _ := s.vault.ReadContent(quay); !strings.HasSuffix(content, "---\nThe quay.\n") {
		t.Errorf("the note is %q, want its body kept", content)
	}
	if len(results) != 1 || len(results[0].Tags) != 0 || results[0].Err != nil {
		t.Errorf("results = %+v, want a written note with no tags", results)
	}
}

func TestExecuteSetsATagOnEveryNoteWhenOnlySomeHaveIt(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port, Sea]", "The quay."), pier: note("", "The pier.")})

	s.execute(t, []string{quay, pier}, []string{"Port"})

	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Port", "Sea"}) {
		t.Errorf("the quay has the tags %q, want Port and Sea as before", got)
	}
	if got := s.getTags(t, pier); !slices.Equal(got, []string{"Port"}) {
		t.Errorf("the pier has the tags %q, want Port", got)
	}
}

func TestExecuteClearsATagFromEveryNoteWhenAllHaveIt(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port, Sea]", "The quay."), dock: note("tags: [Port]", "The dock.")})

	s.execute(t, []string{quay, dock}, []string{"Port"})

	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("the quay has the tags %q, want Sea", got)
	}
	if got := s.getTags(t, dock); len(got) != 0 {
		t.Errorf("the dock has the tags %q, want none", got)
	}
}

func TestExecuteDecidesEachTagOfOneCallOnItsOwn(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port, Sea]", "The quay."), pier: note("tags: [Sea]", "The pier.")})

	s.execute(t, []string{quay, pier}, []string{"Port", "Sea"})

	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Port"}) {
		t.Errorf("the quay has the tags %q, want Port", got)
	}
	if got := s.getTags(t, pier); !slices.Equal(got, []string{"Port"}) {
		t.Errorf("the pier has the tags %q, want Port", got)
	}
}

func TestExecuteAnswersEachPathInTheOrderOfTheRequest(t *testing.T) {
	s := newScene(map[string]string{quay: note("", "The quay."), dock: note("", "The dock."), pier: note("", "The pier.")})

	results := s.execute(t, []string{pier, quay, dock}, []string{"Port"})

	var paths []string
	for _, result := range results {
		paths = append(paths, result.Path)
	}
	if !slices.Equal(paths, []string{pier, quay, dock}) {
		t.Errorf("results are for %q, want the order of the request", paths)
	}
}

func TestExecuteWritesTheOtherNotesWhenOneNoteFails(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port]", "The quay."), pier: note("", "The pier.")})
	s.vault.RefuseWriting(quay, errors.New("disk full"))

	results := s.execute(t, []string{quay, pier}, []string{"Sea"})

	if len(results) != 2 || results[0].Err == nil || results[1].Err != nil {
		t.Fatalf("results = %+v, want an error for the quay and none for the pier", results)
	}
	if got := s.getTags(t, quay); !slices.Equal(got, []string{"Port"}) {
		t.Errorf("the quay has the tags %q, want Port as before", got)
	}
	if got := s.getTags(t, pier); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("the pier has the tags %q, want Sea", got)
	}
	if got := s.getRecent(t); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("recent = %q, want [Sea]", got)
	}
}

func TestExecuteReportsANoteThatIsNotThereAndWritesTheOthers(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})

	results := s.execute(t, []string{"notes/Gone.md", pier}, []string{"Sea"})

	if len(results) != 2 || results[0].Err == nil || results[1].Err != nil {
		t.Fatalf("results = %+v, want an error for the missing note and none for the pier", results)
	}
	if got := s.getTags(t, pier); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("the pier has the tags %q, want Sea", got)
	}
	if got := s.getRecent(t); !slices.Equal(got, []string{"Sea"}) {
		t.Errorf("recent = %q, want [Sea]", got)
	}
}

func TestExecuteWithNoToggleChangesNothing(t *testing.T) {
	s := newScene(map[string]string{quay: note("tags: [Port]", "The quay.")})
	before, _ := s.vault.ReadContent(quay)

	s.execute(t, []string{quay}, nil)

	if after, _ := s.vault.ReadContent(quay); after != before {
		t.Errorf("the note is %q, want %q as before", after, before)
	}
}

func TestListRecentReturnsTheLatestTagFirst(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})

	s.execute(t, []string{pier}, []string{"Port"})
	s.execute(t, []string{pier}, []string{"Sea"})

	if got := s.getRecent(t); !slices.Equal(got, []string{"Sea", "Port"}) {
		t.Errorf("recent = %q, want Sea then Port", got)
	}
}

func TestListRecentDoesNotCountATagThatWasCleared(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})
	s.execute(t, []string{pier}, []string{"Port"})
	s.execute(t, []string{pier}, []string{"Sea"})

	s.execute(t, []string{pier}, []string{"Port"})

	if got := s.getRecent(t); !slices.Equal(got, []string{"Sea", "Port"}) {
		t.Errorf("recent = %q, want Sea then Port as before the clear", got)
	}
}

func TestListRecentMovesATagSetAgainToTheFront(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})
	s.execute(t, []string{pier}, []string{"Port"})
	s.execute(t, []string{pier}, []string{"Sea"})
	s.execute(t, []string{pier}, []string{"Port"})

	s.execute(t, []string{pier}, []string{"Port"})

	if got := s.getRecent(t); !slices.Equal(got, []string{"Port", "Sea"}) {
		t.Errorf("recent = %q, want Port then Sea", got)
	}
}

func TestListRecentSurvivesARestart(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})
	s.execute(t, []string{pier}, []string{"Port", "Sea"})
	s.restart()

	if got := s.getRecent(t); len(got) != 2 || !slices.Contains(got, "Port") || !slices.Contains(got, "Sea") {
		t.Errorf("recent = %q, want Port and Sea after a restart", got)
	}
}

func TestListRecentIsEmptyBeforeAnyTagIsSet(t *testing.T) {
	s := newScene(map[string]string{pier: note("", "The pier.")})

	if got := s.getRecent(t); len(got) != 0 {
		t.Errorf("recent = %q, want none", got)
	}
}

type stubReader struct {
	tags map[string][]string
	err  error
}

func (r stubReader) GetMap(context.Context, domain.VaultID) (map[string][]string, error) {
	return r.tags, r.err
}

type stubWriter struct {
	writes   []host.FrontmatterWrite
	calls    int
	outcomes []host.FrontmatterResult
	err      error
}

func (w *stubWriter) WriteFrontmatter(_ context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error) {
	w.calls++
	w.writes = append(w.writes, writes...)
	if w.err != nil {
		return nil, w.err
	}
	if w.outcomes != nil {
		return w.outcomes, nil
	}
	return make([]host.FrontmatterResult, len(writes)), nil
}

type stubStore struct {
	data      []byte
	readErr   error
	writeErr  error
	readCalls int
}

func (s *stubStore) Read(context.Context, string) ([]byte, error) {
	s.readCalls++
	if s.readErr != nil {
		return nil, s.readErr
	}
	if s.data == nil {
		return nil, host.ErrNotExist
	}
	return s.data, nil
}

func (s *stubStore) Write(_ context.Context, _ string, content []byte) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.data = slices.Clone(content)
	return nil
}

func TestExecuteErrorPaths(t *testing.T) {
	errRead := errors.New("read failed")
	errWrite := errors.New("write failed")

	t.Run("reader error", func(t *testing.T) {
		uc := newUseCase(stubReader{err: errRead}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{}, Store: &stubStore{}}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); !errors.Is(err, errRead) {
			t.Fatalf("err = %v, want %v", err, errRead)
		}
	})

	t.Run("writer error", func(t *testing.T) {
		uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{err: errWrite}, Store: &stubStore{}}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); !errors.Is(err, errWrite) {
			t.Fatalf("err = %v, want %v", err, errWrite)
		}
	})

	t.Run("writer wrong outcome count", func(t *testing.T) {
		uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{outcomes: []host.FrontmatterResult{}}, Store: &stubStore{}}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); err == nil {
			t.Fatal("expected error for mismatched outcome count")
		}
	})

	t.Run("store read error on ListRecent and Execute", func(t *testing.T) {
		st := &stubStore{readErr: errRead}
		uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{}, Store: st}
		})
		if _, err := uc.ListRecent(t.Context(), vaultID); !errors.Is(err, errRead) {
			t.Fatalf("ListRecent err = %v, want %v", err, errRead)
		}
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); !errors.Is(err, errRead) {
			t.Fatalf("Execute err = %v, want %v", err, errRead)
		}
	})

	t.Run("store write error on Execute", func(t *testing.T) {
		st := &stubStore{writeErr: errWrite}
		uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{}, Store: st}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); !errors.Is(err, errWrite) {
			t.Fatalf("Execute err = %v, want %v", err, errWrite)
		}
	})

	t.Run("no changes skips writer and store", func(t *testing.T) {
		w := &stubWriter{err: errWrite}
		st := &stubStore{readErr: errRead}
		uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: w, Store: st}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, nil); err != nil {
			t.Fatalf("Execute err = %v, want nil", err)
		}
		if w.calls != 0 || st.readCalls != 0 {
			t.Fatalf("calls = (write %d, read %d), want (0, 0)", w.calls, st.readCalls)
		}
	})

	t.Run("clearing only skips recent store", func(t *testing.T) {
		w := &stubWriter{}
		st := &stubStore{readErr: errRead}
		uc := newUseCase(stubReader{tags: map[string][]string{pier: {"Port"}}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: w, Store: st}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, []string{"Port"}); err != nil {
			t.Fatalf("Execute err = %v, want nil", err)
		}
		if st.readCalls != 0 {
			t.Fatalf("readCalls = %d, want 0", st.readCalls)
		}
		if len(w.writes) != 1 || w.writes[0].Values[tags.FrontmatterKey] != nil {
			t.Fatalf("writes = %+v, want nil tags value on last tag removal", w.writes)
		}
	})
}

func TestExecuteDeduplicatesAndCapsRecent(t *testing.T) {
	w := &stubWriter{}
	st := &stubStore{}
	uc := newUseCase(stubReader{tags: map[string][]string{}}, func(domain.VaultID) settags.Vault {
		return settags.Vault{Properties: w, Store: st}
	})

	results, err := uc.Execute(t.Context(), vaultID, []string{quay, pier}, []string{"#", "Port", "port"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !slices.Equal(results[0].Tags, []string{"Port"}) || !slices.Equal(results[1].Tags, []string{"Port"}) {
		t.Fatalf("results = %+v, want [Port] for both notes", results)
	}
	if len(w.writes) != 2 || w.writes[0].Values[tags.FrontmatterKey] == nil {
		t.Fatalf("writes = %+v, want non-nil tags value", w.writes)
	}
	recent, err := uc.ListRecent(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recent, []string{"Port"}) {
		t.Fatalf("recent = %q, want [Port] once", recent)
	}

	var many []string
	for i := 1; i <= 21; i++ {
		many = append(many, fmt.Sprintf("tag%02d", i))
	}
	if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, many); err != nil {
		t.Fatal(err)
	}
	recent, err = uc.ListRecent(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 20 {
		t.Fatalf("len(recent) = %d, want 20", len(recent))
	}
}

func newUseCase(reader settags.Reader, open func(domain.VaultID) settags.Vault) *settags.UseCase {
	return settags.New(reader, open, storefile.Recent{})
}

// limitedWriter writes frontmatter as the host does: a call with more than 1000 notes is an error. With laterErr set, every
// call after the first is that error.
type limitedWriter struct {
	stubWriter
	laterErr error
}

func (w *limitedWriter) WriteFrontmatter(ctx context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error) {
	if len(writes) > 1000 {
		return nil, fmt.Errorf("too many notes: %d", len(writes))
	}
	if w.calls > 0 {
		w.err = w.laterErr
	}
	return w.stubWriter.WriteFrontmatter(ctx, writes)
}

func createTaggedNotes(count int) (paths []string, current map[string][]string) {
	current = map[string][]string{}
	for i := range count {
		path := fmt.Sprintf("Note %04d.md", i)
		paths = append(paths, path)
		current[path] = []string{"Port"}
	}
	return paths, current
}

func TestExecuteWritesMoreNotesThanTheLimitOfOneHostCall(t *testing.T) {
	paths, current := createTaggedNotes(1001)
	writer := &limitedWriter{}
	uc := newUseCase(stubReader{tags: current}, func(domain.VaultID) settags.Vault {
		return settags.Vault{Properties: writer, Store: &stubStore{}}
	})

	results, err := uc.Execute(t.Context(), vaultID, paths, []string{"Port"})
	if err != nil {
		t.Fatal(err)
	}

	if len(writer.writes) != 1001 || writer.writes[1000].Path != "Note 1000.md" {
		t.Errorf("the host got %d writes, want one for each of the 1001 notes", len(writer.writes))
	}
	if last := results[1000]; last.Err != nil || len(last.Tags) != 0 {
		t.Errorf("the result of the last note is %+v, want no tag and no error", last)
	}
}

func TestExecuteReportsTheNotesOfALaterHostCallThatFails(t *testing.T) {
	paths, current := createTaggedNotes(1001)
	errStopped := errors.New("the host stopped")
	uc := newUseCase(stubReader{tags: current}, func(domain.VaultID) settags.Vault {
		return settags.Vault{Properties: &limitedWriter{laterErr: errStopped}, Store: &stubStore{}}
	})

	results, err := uc.Execute(t.Context(), vaultID, paths, []string{"Port"})
	if err != nil {
		t.Fatal(err)
	}

	if first := results[0]; first.Err != nil || len(first.Tags) != 0 {
		t.Errorf("the result of the first note is %+v, want no tag and no error", first)
	}
	if last := results[1000]; !errors.Is(last.Err, errStopped) || !slices.Equal(last.Tags, []string{"Port"}) {
		t.Errorf("the result of the last note is %+v, want the tag Port and the error of the host", last)
	}
}

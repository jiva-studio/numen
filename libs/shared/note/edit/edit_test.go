package edit_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

// files are the files of a vault held in memory. A write moves the modification time on, and one held
type files struct {
	content   map[string]string
	kinds     map[string]domain.SourceKind
	clock     time.Time
	stats     map[string]domain.FileStat
	locks     int
	statErr   error
	readErr   error
	lockErr   error
	statCalls int
}

func newFiles(content map[string]string) *files {
	f := &files{
		content: map[string]string{}, kinds: map[string]domain.SourceKind{}, stats: map[string]domain.FileStat{},
		clock: time.Unix(1_700_000_000, 0),
	}
	for path, body := range content {
		f.put(path, body)
	}
	return f
}

func (f *files) put(path, body string) domain.FileStat {
	f.clock = f.clock.Add(time.Second)
	f.content[path] = body
	f.stats[path] = domain.FileStat{Path: path, Kind: domain.KindNote, Size: int64(len(body)), ModTime: f.clock}
	return f.stats[path]
}

func (f *files) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	f.statCalls++
	if f.statErr != nil {
		return domain.FileStat{}, f.statErr
	}
	fp, there := f.stats[path]
	if !there {
		return domain.FileStat{}, fs.ErrNotExist
	}
	if kind, set := f.kinds[path]; set {
		fp.Kind = kind
	}
	fp.Hash = ""
	return fp, nil
}

func (f *files) Read(_ context.Context, path string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	body, there := f.content[path]
	if !there {
		return nil, fs.ErrNotExist
	}
	return []byte(body), nil
}

func (f *files) Write(_ context.Context, path string, content []byte, stat domain.FileStat) (domain.FileStat, error) {
	if !stat.IsZero() && domain.HashContent([]byte(f.content[path])) != stat.Hash {
		return domain.FileStat{}, edit.ErrStale
	}
	return f.put(path, string(content)), nil
}

func (f *files) Create(_ context.Context, path string, content []byte) (domain.FileStat, error) {
	if _, there := f.content[path]; there {
		return domain.FileStat{}, edit.ErrStale
	}
	return f.put(path, string(content)), nil
}

func (f *files) Lock(context.Context) (func(), error) {
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	f.locks++
	return func() { f.locks-- }, nil
}

func getVault() domain.Vault {
	return domain.Vault{ID: "v1", Name: "Physics", Path: "/vaults/Physics"}
}

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

func editing(f *files) edit.Edit {
	return edit.Edit{
		Open:    func(domain.Vault) (edit.Files, error) { return f, nil },
		Clock:   fixedClock(time.Unix(1_700_000_000, 0)),
		Entropy: rand.Reader,
	}
}

func TestANoteIsReadAsItsProse(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "---\ntitle: A\n---\n\nhello\r\nworld\n"})

	got, err := edit.Read(t.Context(), f, "A.md")

	if err != nil || got.Outcome != edit.Ok || got.Body != "\nhello\nworld\n" || got.FileStat.Path != "A.md" {
		t.Errorf("got %+v (%v)", got, err)
	}
}

func TestAReadReturnsWhatIsWrongWithTheNoteAndNotAnError(t *testing.T) {
	big := newFiles(map[string]string{"Big.md": strings.Repeat("x", edit.MaxBytes+1)})
	binary := newFiles(map[string]string{"Bin.md": "\xff\xfe"})
	broken := newFiles(map[string]string{"Broken.md": "---\n: [\n---\nbody"})
	book := newFiles(map[string]string{"B.epub": "x"})
	book.kinds["B.epub"] = domain.KindFile
	cases := []struct {
		name  string
		files *files
		path  string
		want  edit.ReadOutcome
	}{
		{"nothing there", newFiles(nil), "None.md", edit.Missing},
		{"too large", big, "Big.md", edit.TooLarge},
		{"not text", binary, "Bin.md", edit.NotText},
		{"frontmatter that is not YAML", broken, "Broken.md", edit.Unreadable},
		{"not a note", book, "B.epub", edit.NotANote},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			got, err := edit.Read(t.Context(), one.files, one.path)

			if err != nil || got.Outcome != one.want || got.Body != "" || got.Path != one.path {
				t.Errorf("got %+v (%v)", got, err)
			}
		})
	}
}

func TestApply_StampsIDAndLocksWrite(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	read, err := f.StatFile(t.Context(), "A.md")
	if err != nil {
		t.Fatal(err)
	}

	res, err := editing(f).Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody("# B\n") })

	if err != nil || res.IsUnchanged(read) || res.Path != "A.md" || res.Size == 0 {
		t.Fatalf("got %+v (%v)", res, err)
	}
	if got := f.content["A.md"]; !strings.Contains(got, "id:") || !strings.HasSuffix(got, "# B\n") {
		t.Errorf("the note is now %q", got)
	}
	if f.locks != 0 {
		t.Errorf("%d locks were left held", f.locks)
	}
}

func TestAnEditOverANoteThatMovedIsRefused(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	read, err := f.StatFile(t.Context(), "A.md")
	if err != nil {
		t.Fatal(err)
	}
	read.Hash = domain.HashContent([]byte("# A\n"))
	f.put("A.md", "# A, edited by somebody\n")
	e := editing(f)
	e.FileStat = read

	_, err = e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody("# B\n") })

	if !errors.Is(err, edit.ErrStale) || f.content["A.md"] != "# A, edited by somebody\n" {
		t.Errorf("got %v and the note %q", err, f.content["A.md"])
	}
}

func TestABaselineOfTheSameProseLandsWhateverTheFileReturns(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	read, err := f.StatFile(t.Context(), "A.md")
	if err != nil {
		t.Fatal(err)
	}
	f.put("A.md", "# A\n")
	e := editing(f)
	e.ShouldOverwrite = true
	e.Baseline = &edit.Baseline{Prose: "# A\n", FileStat: read}

	_, err = e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody("# B\n") })

	if err != nil || f.content["A.md"] != "# B\n" {
		t.Errorf("got %v and the note %q", err, f.content["A.md"])
	}
}

func TestABaselineOfOtherProseIsStale(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A, changed\n"})
	e := editing(f)
	e.ShouldOverwrite = true
	e.Baseline = &edit.Baseline{Prose: "# A\n", FileStat: domain.FileStat{Path: "A.md", Size: 3}}

	_, err := e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody("# B\n") })

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("got %v", err)
	}
}

func TestApply_OverwriteCreatesMissingNoteElseErrors(t *testing.T) {
	f := newFiles(nil)
	e := editing(f)
	e.ShouldOverwrite = true
	if _, err := e.Apply(t.Context(), getVault(), "New.md", func(doc *markdown.Document) error { return doc.SetBody("# New\n") }); err != nil {
		t.Fatal(err)
	}

	_, err := editing(f).Apply(t.Context(), getVault(), "Other.md", func(doc *markdown.Document) error { return doc.SetBody("x") })

	if f.content["New.md"] != "# New\n" || !errors.Is(err, edit.ErrNoNote) {
		t.Errorf("the new note is %q, and editing a missing one gave %v", f.content["New.md"], err)
	}
}

func TestEdit_EnforcesTheSizeLimitOnTheWholeFile(t *testing.T) {
	const text = "---\ntitle: A\n---\n# A\n"
	f := newFiles(map[string]string{"A.md": text})
	e := editing(f)
	e.Bound = 30
	body := strings.Repeat("x", 20)

	_, err := e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody(body) })

	if !errors.Is(err, edit.ErrTooLarge) || f.content["A.md"] != text {
		t.Errorf("got %v and the note %q", err, f.content["A.md"])
	}
}

func TestAWriteThatLandedIsReportedAlongsideAnIndexUpdateThatFailed(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	e := editing(f)
	busyErr := errors.New("index is busy")
	e.Index = func(context.Context, domain.Vault, []string) error { return busyErr }

	res, err := e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error { return doc.SetBody("# B\n") })

	if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, busyErr) || res.Size == 0 || !strings.HasSuffix(f.content["A.md"], "# B\n") {
		t.Errorf("got %+v (%v)", res, err)
	}
}

func TestANoteIsPointedAtAnotherBelowAType(t *testing.T) {
	f := newFiles(map[string]string{"Sample.md": "---\ntype: sample\n---\n\n# Sample\n"})
	e := editing(f)

	_, err := e.SetLink(t.Context(), getVault(), "Sample.md", "preset", domain.Address{Scheme: domain.SchemeName, Value: "Slow"}, domain.RoleRef)

	if err != nil || !strings.Contains(f.content["Sample.md"], "Slow") {
		t.Errorf("got %v and the note %q", err, f.content["Sample.md"])
	}
}

// Write indexes the note even when the caller cancels its context after the write.
func TestWriteIndexesNoteAfterCallerCancels(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	ctx, cancel := context.WithCancel(t.Context())
	var indexErr error
	e := editing(f)
	e.Index = func(ctx context.Context, _ domain.Vault, _ []string) error {
		indexErr = ctx.Err()
		return indexErr
	}

	_, err := e.Apply(ctx, getVault(), "A.md", func(doc *markdown.Document) error {
		cancel()
		return doc.SetBody("# B\n")
	})

	if err != nil || indexErr != nil {
		t.Fatalf("the index was given a context that ended (%v), and the edit answered %v", indexErr, err)
	}
	if got := f.content["A.md"]; !strings.HasSuffix(got, "# B\n") {
		t.Errorf("the note is now %q", got)
	}
}

func TestPointAtValidationAndRemoval(t *testing.T) {
	f := newFiles(map[string]string{"Sample.md": "---\ntype: sample\nlinks:\n  - to: Slow\n    role: ref\n    type: preset\n---\n\n# Sample\n"})
	e := editing(f)

	if _, err := e.SetLink(t.Context(), getVault(), "Sample.md", "", domain.Address{Scheme: domain.SchemeName, Value: "Slow"}, domain.RoleRef); err == nil {
		t.Error("expected error for empty link type")
	}
	if _, err := e.SetLink(t.Context(), getVault(), "Sample.md", "preset", domain.Address{Scheme: domain.SchemeName, Value: "Slow"}, "invalid-role"); err == nil {
		t.Error("expected error for invalid role")
	}
	if _, err := e.SetLink(t.Context(), getVault(), "Sample.md", "preset", domain.Address{}, ""); err != nil {
		t.Errorf("removing link failed: %v", err)
	}
	if strings.Contains(f.content["Sample.md"], "Slow") {
		t.Errorf("link was not removed: %q", f.content["Sample.md"])
	}
}

func TestReadBoundariesAndErrors(t *testing.T) {
	exactMax := newFiles(map[string]string{"Exact.md": strings.Repeat("a", edit.MaxBytes)})
	got, err := edit.Read(t.Context(), exactMax, "Exact.md")
	if err != nil || got.Outcome != edit.Ok || len(got.Body) != edit.MaxBytes {
		t.Errorf("exact MaxBytes: got outcome %q, len %d, err %v", got.Outcome, len(got.Body), err)
	}

	oneOver := newFiles(map[string]string{"Over.md": strings.Repeat("a", edit.MaxBytes+1)})
	got, err = edit.Read(t.Context(), oneOver, "Over.md")
	if err != nil || got.Outcome != edit.TooLarge || got.FileStat.Size != edit.MaxBytes+1 {
		t.Errorf("one byte over MaxBytes: got outcome %q, size %d, err %v", got.Outcome, got.FileStat.Size, err)
	}

	statNotANote := newFiles(nil)
	statNotANote.statErr = edit.ErrNotANote
	got, err = edit.Read(t.Context(), statNotANote, "X.bin")
	if err != nil || got.Outcome != edit.NotANote {
		t.Errorf("ErrNotANote from StatFile: got %+v, %v", got, err)
	}

	statDiskErr := newFiles(nil)
	statDiskErr.statErr = errors.New("stat disk failure")
	if _, err := edit.Read(t.Context(), statDiskErr, "A.md"); !errors.Is(err, statDiskErr.statErr) {
		t.Errorf("StatFile error: got %v", err)
	}

	readDiskErr := newFiles(map[string]string{"A.md": "hello"})
	readDiskErr.readErr = errors.New("read disk failure")
	if _, err := edit.Read(t.Context(), readDiskErr, "A.md"); !errors.Is(err, readDiskErr.readErr) {
		t.Errorf("Read error: got %v", err)
	}
	readDiskErr.statErr = fs.ErrNotExist
	if _, err := edit.Read(t.Context(), readDiskErr, "A.md"); !errors.Is(err, readDiskErr.readErr) || !strings.HasPrefix(err.Error(), "read A.md:") {
		t.Errorf("Read error without a stat: got %v", err)
	}

	// File missing during StatFile (`target == false`) but present during Read: treated as NotANote.
	unindexed := newFiles(nil)
	unindexed.content["Ghost.md"] = "hello"
	got, err = edit.Read(t.Context(), unindexed, "Ghost.md")
	if err != nil || got.Outcome != edit.NotANote {
		t.Errorf("unindexed file: got %+v, %v", got, err)
	}
}

func TestCheckSizeAndVocabulary(t *testing.T) {
	for _, tc := range []struct {
		name           string
		size, maxBound int
		wantErr        bool
	}{
		{"no bound holds to nothing", 5, 0, false},
		{"a negative bound holds to nothing", 5, -1, false},
		{"a bound of one holds", 5, 1, true},
		{"exactly the bound is allowed", 5, 5, false},
		{"one over the bound fails", 6, 5, true},
		{"under the bound is allowed", 4, 5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := edit.CheckSize("Entropy.md", tc.size, tc.maxBound)
			if got := errors.Is(err, edit.ErrTooLarge); got != tc.wantErr {
				t.Errorf("size %d at bound %d answered %v", tc.size, tc.maxBound, err)
			}
			if err != nil && !strings.Contains(err.Error(), "Entropy.md") {
				t.Errorf("the rejection does not name the note: %v", err)
			}
		})
	}
	if !edit.IsNoNote(fs.ErrNotExist) || !edit.IsNoNote(edit.ErrNotANote) || edit.IsNoNote(errors.New("other")) {
		t.Error("IsNoNote mismatch")
	}
}

func setBody(body string) func(*markdown.Document) error {
	return func(doc *markdown.Document) error { return doc.SetBody(body) }
}

func changeNothing(*markdown.Document) error { return nil }

func TestApplyFailsWhenTheVaultCannotBeOpenedLockedOrRead(t *testing.T) {
	broken := errors.New("the disk did not answer")
	for name, set := range map[string]func(*files, *edit.Edit){
		"open":                  func(_ *files, e *edit.Edit) { e.Open = func(domain.Vault) (edit.Files, error) { return nil, broken } },
		"lock":                  func(f *files, _ *edit.Edit) { f.lockErr = broken },
		"stat":                  func(f *files, _ *edit.Edit) { f.statErr = broken },
		"read":                  func(f *files, _ *edit.Edit) { f.readErr = broken },
		"read for an overwrite": func(f *files, e *edit.Edit) { f.readErr, e.ShouldOverwrite = broken, true },
	} {
		f := newFiles(map[string]string{"A.md": "# A\n"})
		e := editing(f)
		set(f, &e)
		if got, err := e.Apply(t.Context(), getVault(), "A.md", setBody("# B\n")); !errors.Is(err, broken) || !got.IsZero() {
			t.Errorf("%s: got %+v, %v, want the error of the vault", name, got, err)
		}
		if f.content["A.md"] != "# A\n" {
			t.Errorf("%s: the note is now %q", name, f.content["A.md"])
		}
	}
}

func TestApplyReadsTheFileStatOnlyWhenItComparesIt(t *testing.T) {
	for _, c := range []struct {
		name                                  string
		hasStat, shouldOverwrite, hasBaseline bool
		want                                  int
	}{
		{"nothing given", false, false, false, 1},
		{"a file stat", true, false, false, 0},
		{"an overwrite", false, true, false, 0},
		{"a file stat and an overwrite", true, true, false, 0},
		{"a file stat and a baseline", true, false, true, 1},
		{"a baseline and an overwrite", false, true, true, 1},
	} {
		f := newFiles(map[string]string{"A.md": "# A\n"})
		stat := f.stats["A.md"]
		stat.Hash = domain.HashContent([]byte("# A\n"))
		e := editing(f)
		e.ShouldOverwrite = c.shouldOverwrite
		if c.hasStat {
			e.FileStat = stat
		}
		if c.hasBaseline {
			e.Baseline = &edit.Baseline{Prose: "# A\n", FileStat: stat}
		}
		if _, err := e.Apply(t.Context(), getVault(), "A.md", setBody("# B\n")); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if f.statCalls != c.want {
			t.Errorf("%s: the file stat was read %d times, want %d", c.name, f.statCalls, c.want)
		}
	}
}

func TestABaselineOfOtherProseWithTheHashOfTheFileIsNotStale(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	stat := f.stats["A.md"]
	stat.Hash = domain.HashContent([]byte("# A\n"))
	e := editing(f)
	e.FileStat = stat
	e.Baseline = &edit.Baseline{Prose: "different prose", FileStat: stat}

	if _, err := e.Apply(t.Context(), getVault(), "A.md", setBody("# B\n")); err != nil {
		t.Errorf("got %v, want the edit written", err)
	}
}

func TestGetProseSelectsTheTextThatMakesAnotherVersion(t *testing.T) {
	for name, c := range map[string]struct {
		found string
		want  int
	}{
		"another title": {"---\ntitle: B\n---\nold\n", 1},
		"another tag":   {"---\ntitle: A\ntags: [new]\n---\nold\n", 0},
	} {
		f := newFiles(map[string]string{"A.md": c.found})
		e := editing(f)
		e.Baseline = &edit.Baseline{Prose: "A", FileStat: domain.FileStat{Path: "A.md", Hash: "seen"}}
		e.GetProse = func(doc *markdown.Document) string {
			title, _ := doc.Frontmatter().GetTitle()
			return title
		}
		kept := 0
		e.KeepOther = func(_ context.Context, content []byte) error {
			if string(content) != c.found {
				t.Errorf("%s: the other version is %q, want %q", name, content, c.found)
			}
			kept++
			return nil
		}

		_, err := e.Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error {
			return doc.Frontmatter().SetScalar("title", "C")
		})

		if err != nil || kept != c.want {
			t.Errorf("%s: %d versions were kept (%v), want %d", name, kept, err, c.want)
		}
	}
}

func TestABaselineOfADeletedNoteIsStale(t *testing.T) {
	f := newFiles(nil)
	e := editing(f)
	e.ShouldOverwrite = true
	e.Baseline = &edit.Baseline{Prose: "# Old\n", FileStat: domain.FileStat{Path: "New.md", Size: 6}}

	_, err := e.Apply(t.Context(), getVault(), "New.md", setBody("# Created\n"))

	if _, exists := f.content["New.md"]; exists || !errors.Is(err, edit.ErrStale) {
		t.Errorf("got %v and created = %v, want ErrStale and no note", err, exists)
	}
}

func TestAnEditIsStaleWhenTheFileChangesAfterItWasRead(t *testing.T) {
	f := newFiles(map[string]string{"A.md": "# A\n"})
	f.kinds["A.md"] = ""

	_, err := editing(f).Apply(t.Context(), getVault(), "A.md", func(doc *markdown.Document) error {
		f.put("A.md", "# Concurrent\n")
		return doc.SetBody("# B\n")
	})

	if !errors.Is(err, edit.ErrStale) || f.content["A.md"] != "# Concurrent\n" {
		t.Errorf("got %v and the note %q", err, f.content["A.md"])
	}
}

func TestAnEditOfSomethingThatIsNoNoteNamesThePath(t *testing.T) {
	missing := newFiles(nil)
	withStat := editing(missing)
	withStat.FileStat = domain.FileStat{Path: "Missing.md", Size: 1}
	if _, err := withStat.Apply(t.Context(), getVault(), "Missing.md", changeNothing); !errors.Is(err, edit.ErrNoNote) || !strings.HasPrefix(err.Error(), "read Missing.md:") {
		t.Errorf("a missing file: got %v", err)
	}

	unstated := newFiles(map[string]string{"A.md": "# A\n"})
	unstated.statErr = fs.ErrNotExist
	if _, err := editing(unstated).Apply(t.Context(), getVault(), "A.md", changeNothing); !errors.Is(err, edit.ErrNoNote) || !strings.HasPrefix(err.Error(), "look at A.md:") {
		t.Errorf("a file without a stat: got %v", err)
	}

	book := newFiles(map[string]string{"Book.epub": "content"})
	book.kinds["Book.epub"] = domain.KindFile
	if _, err := editing(book).Apply(t.Context(), getVault(), "Book.epub", changeNothing); !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("a book: got %v, want ErrNotANote", err)
	}
}

func TestAnEditOfFrontmatterThatCannotBeReadChangesNothing(t *testing.T) {
	const broken = "---\ntitle: [unclosed\n---\n# A\n"
	f := newFiles(map[string]string{"A.md": broken})
	isCalled := false

	_, err := editing(f).Apply(t.Context(), getVault(), "A.md", func(*markdown.Document) error {
		isCalled = true
		return nil
	})

	if !errors.Is(err, edit.ErrUnreadable) || !strings.HasPrefix(err.Error(), "A.md:") {
		t.Errorf("got %v, want ErrUnreadable of A.md", err)
	}
	if isCalled || f.content["A.md"] != broken {
		t.Errorf("the change ran = %v, and the note is %q", isCalled, f.content["A.md"])
	}
}

func TestAnEditThatFailsWritesNothing(t *testing.T) {
	refused := errors.New("change failed")
	f := newFiles(map[string]string{"A.md": "# A\n"})
	if _, err := editing(f).Apply(t.Context(), getVault(), "A.md", func(*markdown.Document) error { return refused }); !errors.Is(err, refused) || !strings.HasPrefix(err.Error(), "A.md:") {
		t.Errorf("the change: got %v", err)
	}

	withoutEntropy := editing(f)
	withoutEntropy.Entropy = nil
	if _, err := withoutEntropy.Apply(t.Context(), getVault(), "A.md", changeNothing); !errors.Is(err, ulid.ErrNoEntropy) {
		t.Errorf("the identifier: got %v, want ErrNoEntropy", err)
	}
	if f.content["A.md"] != "# A\n" {
		t.Errorf("the note is now %q", f.content["A.md"])
	}

	const unterminated = "---\ntitle: A\n"
	f.put("Half.md", unterminated)
	if _, err := editing(f).Apply(t.Context(), getVault(), "Half.md", changeNothing); !errors.Is(err, markdown.ErrUnterminated) || f.content["Half.md"] != unterminated {
		t.Errorf("an unterminated frontmatter: got %v and the note %q", err, f.content["Half.md"])
	}
}

func TestApply_OverwriteOfMissingNoteWritesOnlyTheNewText(t *testing.T) {
	f := newFiles(nil)
	e := editing(f)
	e.ShouldOverwrite = true

	_, err := e.Apply(t.Context(), getVault(), "New.md", func(doc *markdown.Document) error {
		return doc.SetBody("Mine.\n")
	})

	if err != nil || f.content["New.md"] != "Mine.\n" {
		t.Errorf("got %v and the note %q", err, f.content["New.md"])
	}
}

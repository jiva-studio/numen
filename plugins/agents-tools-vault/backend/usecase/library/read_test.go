package library

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/textplace"
)

type stubFileReader struct {
	readRangeFn func(ctx context.Context, path string, start, length int) (host.FileRange, error)
}

func (s *stubFileReader) StatFile(_ context.Context, _ string) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (s *stubFileReader) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, nil
}

func (s *stubFileReader) ReadRange(ctx context.Context, path string, start, length int) (host.FileRange, error) {
	if s.readRangeFn != nil {
		return s.readRangeFn(ctx, path, start, length)
	}
	return host.FileRange{}, nil
}

type stubNoteLookup struct{}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookup) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubNoteLookup) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, nil
}

type stubVersionLister struct {
	listFn func(ctx context.Context, path string) (host.TextVersionList, error)
}

func (s *stubVersionLister) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if s.listFn != nil {
		return s.listFn(ctx, path)
	}
	return host.TextVersionList{}, nil
}

type stubTextReader struct {
	readTextFn      func(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error)
	readTextRangeFn func(ctx context.Context, path string, id domain.TextVersionID, start, length int) (host.TextRange, error)
}

func (s *stubTextReader) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error) {
	if s.readTextFn != nil {
		return s.readTextFn(ctx, path, id, cursor)
	}
	return host.TextPage{}, nil
}

func (s *stubTextReader) ReadTextRange(ctx context.Context, path string, id domain.TextVersionID, start, length int) (host.TextRange, error) {
	if s.readTextRangeFn != nil {
		return s.readTextRangeFn(ctx, path, id, start, length)
	}
	return host.TextRange{}, nil
}

type stubTextSearch struct{}

func (s *stubTextSearch) SearchText(_ context.Context, _ host.SearchResultQuery) ([]host.SearchResult, error) {
	return nil, nil
}

func TestLibraryReadRejectsChatAddressesBeforeFileLookup(t *testing.T) {
	uc := New(nil, nil, nil, nil, nil)
	const uri = "numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801/ad202bda-c58c-4fbb-b70f-0612fdcfeb93"
	if _, err := uc.Read(t.Context(), ReadRequest{Path: uri}); err == nil || !strings.Contains(err.Error(), uri) {
		t.Fatalf("chat address: %v", err)
	}
	if _, err := uc.Read(t.Context(), ReadRequest{Path: uri + "/extra"}); err == nil || err.Error() != "invalid chat address" {
		t.Fatalf("invalid address: %v", err)
	}
}

func TestReadPlainTextAndLengthBounds(t *testing.T) {
	errList := errors.New("list error")
	errRead := errors.New("read error")

	t.Run("nil texts port returns no library error", func(t *testing.T) {
		uc := New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, nil, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md"})
		if !errors.Is(err, errNoLibrary) {
			t.Fatalf("got error %v, want %v", err, errNoLibrary)
		}
	})

	t.Run("list versions error is wrapped", func(t *testing.T) {
		versions := &stubVersionLister{
			listFn: func(_ context.Context, _ string) (host.TextVersionList, error) {
				return host.TextVersionList{}, errList
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, &stubTextReader{}, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md"})
		if !errors.Is(err, errList) {
			t.Fatalf("got error %v, want wrapped %v", err, errList)
		}
	})

	t.Run("default, minimum, and clamped read lengths", func(t *testing.T) {
		cases := []struct {
			name       string
			inLength   int
			wantLength int
		}{
			{name: "zero uses default 20000", inLength: 0, wantLength: 20000},
			{name: "one passes through", inLength: 1, wantLength: 1},
			{name: "above max clamps to 50000", inLength: 60000, wantLength: 50000},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var gotLength int
				files := &stubFileReader{
					readRangeFn: func(_ context.Context, _ string, _, length int) (host.FileRange, error) {
						gotLength = length
						return host.FileRange{Text: "ok", Start: 0, Stat: domain.FileStat{Size: 2}}, nil
					},
				}
				uc := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
				if _, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md", Length: tc.inLength}); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if gotLength != tc.wantLength {
					t.Fatalf("ReadRange length = %d, want %d", gotLength, tc.wantLength)
				}
			})
		}
	})

	t.Run("plain text read error is wrapped", func(t *testing.T) {
		files := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{}, errRead
			},
		}
		uc := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md"})
		if !errors.Is(err, errRead) {
			t.Fatalf("got error %v, want wrapped %v", err, errRead)
		}
	})

	t.Run("plain text rejects page request", func(t *testing.T) {
		files := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{Text: "hello", Start: 0, Stat: domain.FileStat{Size: 5}}, nil
			},
		}
		uc := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md", Page: 1})
		if err == nil || !strings.Contains(err.Error(), "no pages") {
			t.Fatalf("got error %v, want no pages error", err)
		}
	})

	t.Run("plain text rejects start past end", func(t *testing.T) {
		files := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{Text: "", Start: 10, Stat: domain.FileStat{Size: 5}}, nil
			},
		}
		uc := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
		if _, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md", Start: 10}); err == nil {
			t.Fatal("expected error for start past end")
		}
	})
}

func TestReadVersionAndFindPage(t *testing.T) {
	liveVersion := domain.TextVersion{
		Path:     "books/sample.pdf",
		PluginID: "ocr",
		Key:      "v1",
		Kind:     "ocr",
	}
	liveID := liveVersion.GetID()
	versions := &stubVersionLister{
		listFn: func(_ context.Context, _ string) (host.TextVersionList, error) {
			return host.TextVersionList{Versions: []domain.TextVersion{liveVersion}, Live: liveID}, nil
		},
	}
	errRead := errors.New("range read failed")
	errPage := errors.New("page read failed")

	t.Run("readTextRange error is wrapped", func(t *testing.T) {
		texts := &stubTextReader{
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, _, _ int) (host.TextRange, error) {
				return host.TextRange{}, errRead
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf"})
		if !errors.Is(err, errRead) {
			t.Fatalf("got error %v, want wrapped %v", err, errRead)
		}
	})

	t.Run("empty page uses readEmptyPage with length 1", func(t *testing.T) {
		var gotStart, gotLength int
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				return host.TextPage{
					Segments: []domain.TextSegment{
						{Text: "hello", Selector: domain.Selector(`{"page":1}`)},
						{Text: "", Selector: domain.Selector(`{"page":2}`)},
					},
				}, nil
			},
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, length int) (host.TextRange, error) {
				gotStart, gotLength = start, length
				return host.TextRange{
					Segments: []domain.TextSegment{{Text: "should-not-appear"}},
					Start:    start,
					Size:     10,
				}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		got, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 2})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotStart != 5 || gotLength != 1 {
			t.Fatalf("ReadTextRange called with (%d, %d), want (5, 1)", gotStart, gotLength)
		}
		if got.Text != "" || got.Start != 5 || got.Size != 10 {
			t.Fatalf("unexpected empty page result: %+v", got)
		}
	})

	t.Run("findPage propagates ReadText error", func(t *testing.T) {
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				return host.TextPage{}, errPage
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 1})
		if !errors.Is(err, errPage) {
			t.Fatalf("got error %v, want wrapped %v", err, errPage)
		}
	})

	t.Run("findPage returns error on invalid segment selector", func(t *testing.T) {
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				return host.TextPage{
					Segments: []domain.TextSegment{{Text: "hello", Selector: domain.Selector(`{bad`)}},
				}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		if _, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 1}); err == nil {
			t.Fatal("expected error for invalid selector")
		}
	})

	t.Run("findPage handles empty first batch and multi-page offset", func(t *testing.T) {
		var gotStart, gotLength int
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, cursor string) (host.TextPage, error) {
				switch cursor {
				case "":
					return host.TextPage{Segments: nil, NextCursor: "c1"}, nil
				case "c1":
					return host.TextPage{
						Segments:   []domain.TextSegment{{Text: "abc", Selector: domain.Selector(`{"page":1}`)}},
						NextCursor: "c2",
					}, nil
				default:
					return host.TextPage{
						Segments: []domain.TextSegment{{Text: "defg", Selector: domain.Selector(`{"page":2}`)}},
					}, nil
				}
			},
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, length int) (host.TextRange, error) {
				gotStart, gotLength = start, length
				return host.TextRange{
					Segments: []domain.TextSegment{{Text: "defg", Selector: domain.Selector(`{"page":2}`)}},
					Start:    start,
					Size:     7,
				}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		got, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 2})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotStart != 3 || gotLength != 4 || got.Text != "defg" {
			t.Fatalf("gotStart=%d gotLength=%d text=%q, want 3, 4, defg", gotStart, gotLength, got.Text)
		}
	})

	t.Run("findPage stops early once past requested page", func(t *testing.T) {
		calls := 0
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				calls++
				if calls > 1 {
					return host.TextPage{}, errors.New("unexpected extra page fetch")
				}
				return host.TextPage{
					Segments: []domain.TextSegment{
						{Text: "abc", Selector: domain.Selector(`{"page":1}`)},
						{Text: "def", Selector: domain.Selector(`{"page":2}`)},
					},
					NextCursor: "more",
				}, nil
			},
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, _ int) (host.TextRange, error) {
				return host.TextRange{
					Segments: []domain.TextSegment{{Text: "abc", Selector: domain.Selector(`{"page":1}`)}},
					Start:    start,
					Size:     6,
				}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		got, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 1})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 1 || got.Text != "abc" {
			t.Fatalf("calls=%d text=%q, want 1, abc", calls, got.Text)
		}
	})

	t.Run("findPage rejects repeated cursor with zero range", func(t *testing.T) {
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				return host.TextPage{
					Segments:   []domain.TextSegment{{Text: "abc", Selector: domain.Selector(`{"page":1}`)}},
					NextCursor: "same",
				}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		start, end, err := uc.findPage(t.Context(), "books/sample.pdf", liveID, 2)
		if err == nil || !strings.Contains(err.Error(), "twice") {
			t.Fatalf("got error %v, want repeated cursor error", err)
		}
		if start != 0 || end != 0 {
			t.Fatalf("got (%d, %d), want (0, 0)", start, end)
		}
	})
}

func TestReadReturnsTheRangeWithItsVersionAndItsPlaces(t *testing.T) {
	version := domain.TextVersion{Path: "Tides.pdf", PluginID: "ocr", Key: "v1", Kind: "ocr"}
	stored := &testsupport.Library{
		Versions: host.TextVersionList{Live: version.GetID(), Versions: []domain.TextVersion{
			version, {Path: "Tides.pdf", PluginID: "ocr", Key: "v0", Kind: "draft"},
		}},
		Range: host.TextRange{Start: 4, Size: 30, Segments: []domain.TextSegment{
			{Text: "high ", Selector: `{"page":1}`}, {Text: "low", Selector: `{"page":2}`},
		}},
	}
	vault := testsupport.NewVault(nil)

	got, err := New(vault, vault, stored, stored, stored).Read(t.Context(), ReadRequest{Path: "Tides.pdf", Start: 4, Length: 8})
	if err != nil {
		t.Fatal(err)
	}

	next := 12
	want := Text{
		Path: "Tides.pdf", Kind: "ocr", Version: "ocr/v1", Text: "high low", Start: 4, Size: 30, NextStart: &next,
		Ranges: []Range{{Start: 4, Length: 5, Place: &textplace.Place{Page: 1}}, {Start: 9, Length: 3, Place: &textplace.Place{Page: 2}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Read gave %+v, want %+v", got, want)
	}
	if calls := []testsupport.Call{{"ReadTextRange", "Tides.pdf", version.GetID(), 4, 8}}; !reflect.DeepEqual(stored.Calls, calls) {
		t.Errorf("the host got %+v, want %+v", stored.Calls, calls)
	}
}

func TestReadOfATextFileReturnsThePartAndWhereTheTextContinues(t *testing.T) {
	next := 9
	for _, c := range []struct {
		text string
		next *int
	}{
		{"flows", &next},
		{"flows from hot to cold", nil},
	} {
		files := &stubFileReader{readRangeFn: func(_ context.Context, _ string, start, _ int) (host.FileRange, error) {
			return host.FileRange{Text: c.text, Start: start, Stat: domain.FileStat{Size: 26}}, nil
		}}

		got, err := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{}).
			Read(t.Context(), ReadRequest{Path: "Heat.md", Start: 4})
		if err != nil {
			t.Fatal(err)
		}

		if want := (Text{Path: "Heat.md", Text: c.text, Start: 4, Size: 26, NextStart: c.next}); !reflect.DeepEqual(got, want) {
			t.Errorf("Read gave %+v, want %+v", got, want)
		}
	}
}

func TestReadRejectsAPartThatIsNotValidBeforeItAsksTheHost(t *testing.T) {
	versions := &stubVersionLister{listFn: func(context.Context, string) (host.TextVersionList, error) {
		t.Error("Read listed the text versions")
		return host.TextVersionList{}, nil
	}}
	uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, &stubTextReader{}, &stubTextSearch{})
	for _, in := range []ReadRequest{
		{Path: "Tides.pdf", Page: 2, Start: 5},
		{Path: "Tides.pdf", Page: -1},
		{Path: "Tides.pdf", Start: -1},
		{Path: "Tides.pdf", Length: -1},
	} {
		if got, err := uc.Read(t.Context(), in); err == nil {
			t.Errorf("Read of %+v gave %+v, want an error", in, got)
		}
	}
}

package settags_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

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

func newWrite(path string, value any) host.FrontmatterWrite {
	return host.FrontmatterWrite{Path: path, Values: map[string]any{tags.FrontmatterKey: value}}
}

func TestExecuteWritesTheNewTagsOfEachNoteItChanges(t *testing.T) {
	for name, c := range map[string]struct {
		current map[string][]string
		paths   []string
		toggles []string
		writes  []host.FrontmatterWrite
		tags    [][]string
	}{
		"a note with no tag gets the tags": {
			nil, []string{pier}, []string{"Port", "Sea"},
			[]host.FrontmatterWrite{newWrite(pier, []string{"Port", "Sea"})}, [][]string{{"Port", "Sea"}},
		},
		"one of several tags is cleared and the others keep their order": {
			map[string][]string{dock: {"Port", "Sea", "Quay"}}, []string{dock}, []string{"Sea"},
			[]host.FrontmatterWrite{newWrite(dock, []string{"Port", "Quay"})}, [][]string{{"Port", "Quay"}},
		},
		"one tag is set and another is cleared": {
			map[string][]string{quay: {"Port", "Sea"}}, []string{quay}, []string{"Port", "Wharf"},
			[]host.FrontmatterWrite{newWrite(quay, []string{"Sea", "Wharf"})}, [][]string{{"Sea", "Wharf"}},
		},
		"a tag is cleared in another spelling": {
			map[string][]string{quay: {"Projects/Web", "Sea"}}, []string{quay}, []string{"projects/web"},
			[]host.FrontmatterWrite{newWrite(quay, []string{"Sea"})}, [][]string{{"Sea"}},
		},
		"the key is removed with the last tag": {
			map[string][]string{quay: {"Port"}}, []string{quay}, []string{"Port"},
			[]host.FrontmatterWrite{newWrite(quay, nil)}, [][]string{nil},
		},
		"a tag only some notes have is set on the others": {
			map[string][]string{quay: {"Port", "Sea"}}, []string{quay, pier}, []string{"Port"},
			[]host.FrontmatterWrite{newWrite(pier, []string{"Port"})}, [][]string{{"Port", "Sea"}, {"Port"}},
		},
		"a tag every note has is cleared from all": {
			map[string][]string{quay: {"Port", "Sea"}, dock: {"Port"}}, []string{quay, dock}, []string{"Port"},
			[]host.FrontmatterWrite{newWrite(quay, []string{"Sea"}), newWrite(dock, nil)}, [][]string{{"Sea"}, nil},
		},
		"each tag is decided on its own": {
			map[string][]string{quay: {"Port", "Sea"}, pier: {"Sea"}}, []string{quay, pier}, []string{"Port", "Sea"},
			[]host.FrontmatterWrite{newWrite(quay, []string{"Port"}), newWrite(pier, []string{"Port"})}, [][]string{{"Port"}, {"Port"}},
		},
		"the notes keep the order of the request": {
			nil, []string{pier, quay, dock}, []string{"Port"},
			[]host.FrontmatterWrite{newWrite(pier, []string{"Port"}), newWrite(quay, []string{"Port"}), newWrite(dock, []string{"Port"})},
			[][]string{{"Port"}, {"Port"}, {"Port"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			writer := &stubWriter{}
			uc := newUseCase(stubReader{tags: c.current}, func(domain.VaultID) settags.Vault {
				return settags.Vault{Properties: writer, Store: &stubStore{}}
			})

			results, err := uc.Execute(t.Context(), vaultID, c.paths, c.toggles)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(writer.writes, c.writes) {
				t.Errorf("the host got %v, want %v", writer.writes, c.writes)
			}
			for i, result := range results {
				if result.Path != c.paths[i] || result.Err != nil || !slices.Equal(result.Tags, c.tags[i]) {
					t.Errorf("result %d is %+v, want %s with the tags %q", i, result, c.paths[i], c.tags[i])
				}
			}
			if len(results) != len(c.paths) {
				t.Errorf("%d results for %d notes", len(results), len(c.paths))
			}
		})
	}
}

func TestExecuteReportsTheNoteTheHostDidNotWriteWithItsOldTags(t *testing.T) {
	errDisk := errors.New("disk full")
	writer, store := &stubWriter{outcomes: []host.FrontmatterResult{{Err: errDisk}, {}}}, &stubStore{}
	uc := newUseCase(stubReader{tags: map[string][]string{quay: {"Port"}}}, func(domain.VaultID) settags.Vault {
		return settags.Vault{Properties: writer, Store: store}
	})

	results, err := uc.Execute(t.Context(), vaultID, []string{quay, pier}, []string{"Sea"})
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(results[0].Err, errDisk) || !slices.Equal(results[0].Tags, []string{"Port"}) {
		t.Errorf("the result of the quay is %+v, want the tag Port and the error of the host", results[0])
	}
	if results[1].Err != nil || !slices.Equal(results[1].Tags, []string{"Sea"}) {
		t.Errorf("the result of the pier is %+v, want the tag Sea", results[1])
	}
	if recent, err := uc.ListRecent(t.Context(), vaultID); err != nil || !slices.Equal(recent, []string{"Sea"}) {
		t.Errorf("recent is %q, %v, want the tag Sea of the pier", recent, err)
	}
}

func TestListRecentReturnsTheTagsThatWereSetTheLatestFirst(t *testing.T) {
	store := &stubStore{}
	for _, step := range []struct {
		current []string
		toggles []string
		want    []string
	}{
		{nil, nil, nil},
		{nil, []string{"Port"}, []string{"Port"}},
		{[]string{"Port"}, []string{"Sea"}, []string{"Sea", "Port"}},
		{[]string{"Port", "Sea"}, []string{"Port"}, []string{"Sea", "Port"}},
		{[]string{"Sea"}, []string{"Port"}, []string{"Port", "Sea"}},
		{[]string{"Sea", "Port"}, []string{"Quay", "Wharf"}, []string{"Wharf", "Quay", "Port", "Sea"}},
	} {
		uc := newUseCase(stubReader{tags: map[string][]string{pier: step.current}}, func(domain.VaultID) settags.Vault {
			return settags.Vault{Properties: &stubWriter{}, Store: store}
		})
		if _, err := uc.Execute(t.Context(), vaultID, []string{pier}, step.toggles); err != nil {
			t.Fatal(err)
		}

		recent, err := uc.ListRecent(t.Context(), vaultID)

		if err != nil || !slices.Equal(recent, step.want) {
			t.Errorf("recent after %q on a note with %q is %q, %v, want %q", step.toggles, step.current, recent, err, step.want)
		}
	}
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

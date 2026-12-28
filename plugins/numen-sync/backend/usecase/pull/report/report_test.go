package report

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
)

// heldLimit is the most changes a pull holds in one list.
const heldLimit = 100_000

func ignore(string, error) {}

type spyHealth struct {
	reported map[string]health.Item
	cleared  []string
}

func (s *spyHealth) Report(_ context.Context, item health.Item) error {
	s.reported[item.Key] = item
	return nil
}

func (s *spyHealth) Clear(_ context.Context, key string) error {
	s.cleared = append(s.cleared, key)
	return nil
}

func TestAddRollback_FailsWhenTheListIsAtTheLimit(t *testing.T) {
	r := &Report{rolledBack: make([]string, heldLimit)}
	if err := r.AddRollback("a.md"); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("list at the limit = %v, want ErrTooManyPages", err)
	}
}

func TestAddJump_FailsWhenTheListIsAtTheLimit(t *testing.T) {
	r := &Report{jumped: make([]string, heldLimit)}
	if err := r.AddJump("a.md"); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("list at the limit = %v, want ErrTooManyPages", err)
	}
}

func TestCheckUnsavedRoom_FailsWhenTheListIsAtTheLimit(t *testing.T) {
	r := &Report{unsaved: make([]string, heldLimit-1)}
	if err := r.CheckUnsavedRoom(); err != nil {
		t.Errorf("list one short of the limit = %v, want room", err)
	}
	r.unsaved = append(r.unsaved, "a.md")
	if err := r.CheckUnsavedRoom(); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("list at the limit = %v, want ErrTooManyPages", err)
	}
}

func TestAddJumpAndAddUnsaved_KeepAFileOnce(t *testing.T) {
	r := New(&spyHealth{reported: map[string]health.Item{}, cleared: nil}, "v1", ignore)
	for range 2 {
		if err := r.AddJump("a.md"); err != nil {
			t.Fatal(err)
		}
		r.AddUnsaved("b.md")
	}
	if !slices.Equal(r.jumped, []string{"a.md"}) || !slices.Equal(r.unsaved, []string{"b.md"}) {
		t.Errorf("jumped = %v unsaved = %v, want one each", r.jumped, r.unsaved)
	}
}

func TestReportRollbacks_ClearsWithoutRollbacksAndShowsTheFirst(t *testing.T) {
	spy := &spyHealth{reported: map[string]health.Item{}, cleared: nil}
	r := New(spy, "v1", ignore)
	if err := r.ReportRollbacks(t.Context()); err != nil {
		t.Fatalf("ReportRollbacks(empty) err = %v", err)
	}
	if !slices.Equal(spy.cleared, []string{KeyRollback}) {
		t.Errorf("cleared = %v, want [%s]", spy.cleared, KeyRollback)
	}
	for _, name := range []string{"first.md", "second.md"} {
		if err := r.AddRollback(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.ReportRollbacks(t.Context()); err != nil {
		t.Fatalf("ReportRollbacks(non-empty) err = %v", err)
	}
	item, ok := spy.reported[KeyRollback]
	if !ok || item.Detail != "first.md" || item.Severity != health.Error {
		t.Errorf("reported rollback = (%+v, %v)", item, ok)
	}
}

func TestTheHealthItemsOfAPullAreValid(t *testing.T) {
	long := strings.Repeat("Грядки/", 100) + "a.md"
	spy := &spyHealth{reported: map[string]health.Item{}, cleared: nil}
	r := New(spy, "01M7WEFFR86SKR8EG3SV5HF4XS", ignore)
	if err := errors.Join(r.AddFailure(long, note.ErrNoBlob), r.AddRollback(long), r.AddJump(long)); err != nil {
		t.Fatal(err)
	}
	r.AddUnsaved(long)

	if err := errors.Join(r.ReportFailures(t.Context()), r.ReportRollbacks(t.Context()), r.ReportJumps(t.Context()), r.ReportUnsaved(t.Context())); err != nil {
		t.Fatal(err)
	}

	if len(spy.reported) != 4 {
		t.Fatalf("reported = %+v, want four items", spy.reported)
	}
	for key, item := range spy.reported {
		if !healthkeytest.IsValid(key) {
			t.Errorf("the key %q is not valid", key)
		}
		if count := utf8.RuneCountInString(item.Text); count == 0 || count > health.MaxTextLength {
			t.Errorf("the text %q of %q has %d characters, want 1 to %d", item.Text, key, count, health.MaxTextLength)
		}
		if count := utf8.RuneCountInString(item.Detail); count == 0 || count > health.MaxDetailLength {
			t.Errorf("the detail of %q has %d characters, want 1 to %d", key, count, health.MaxDetailLength)
		}
	}
}

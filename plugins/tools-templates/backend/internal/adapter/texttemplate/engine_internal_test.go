package texttemplate

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"text/template"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-templates/backend/domain/engine"
)

func TestLimitedWriterErrorsAndBoundaries(t *testing.T) {
	checkErr := errors.New("canceled")
	failing := &limitedWriter{check: func() error { return checkErr }}
	if n, err := failing.Write([]byte("hi")); n != 0 || !errors.Is(err, checkErr) {
		t.Fatalf("check error: got (%d, %v), want (0, %v)", n, err, checkErr)
	}

	w := &limitedWriter{check: func() error { return nil }}
	first := strings.Repeat("a", engine.MaxOutput-2)
	if n, err := w.Write([]byte(first)); n != len(first) || err != nil {
		t.Fatalf("first write: got (%d, %v)", n, err)
	}
	if n, err := w.Write([]byte("abc")); n != 0 || !errors.Is(err, engine.ErrOutputTooLarge) {
		t.Fatalf("overflow write: got (%d, %v), want (0, engine.ErrOutputTooLarge)", n, err)
	}
	if n, err := w.Write([]byte("ab")); n != 2 || err != nil {
		t.Fatalf("exact boundary write: got (%d, %v), want (2, nil)", n, err)
	}
}

func TestPassStoppedIDsAndFields(t *testing.T) {
	shared := new(ids)
	p1 := newPass(engine.Data{Entropy: rand.Reader}, nil, shared)
	id1, err := p1.newID()
	if err != nil {
		t.Fatal(err)
	}
	id2, err := p1.newID()
	if err != nil {
		t.Fatal(err)
	}
	if id1 == id2 {
		t.Fatalf("expected distinct ids, got %q", id1)
	}

	p2 := newPass(engine.Data{Entropy: rand.Reader}, map[string]string{}, shared)
	got1, err := p2.newID()
	if err != nil || got1 != id1 {
		t.Fatalf("second pass id1 = (%q, %v), want %q", got1, err, id1)
	}
	got2, err := p2.newID()
	if err != nil || got2 != id2 {
		t.Fatalf("second pass id2 = (%q, %v), want %q", got2, err, id2)
	}

	if _, err := p2.registerField(engine.KindText, "missing", nil, ""); !errors.Is(err, errFieldUnmet) {
		t.Fatalf("unmet field err = %v, want errFieldUnmet", err)
	}

	p1.stopped.Store(true)
	if _, err := p1.newID(); !errors.Is(err, engine.ErrTooSlow) {
		t.Fatalf("stopped newID err = %v, want ErrTooSlow", err)
	}
	if _, err := p1.registerField(engine.KindText, "x", nil, "d"); !errors.Is(err, engine.ErrTooSlow) {
		t.Fatalf("stopped registerField err = %v, want ErrTooSlow", err)
	}
}

func TestRegisterFieldCollectsAndDetectsKindClash(t *testing.T) {
	p := newPass(engine.Data{Entropy: rand.Reader}, nil, new(ids))
	val, err := p.registerField(engine.KindText, "topic", []string{}, "news")
	if err != nil || val != "news" || p.vars["topic"] != "news" {
		t.Fatalf("first registerField = (%q, %v), vars = %v", val, err, p.vars)
	}
	again, err := p.registerField(engine.KindText, "topic", []string{}, "ignored")
	if err != nil || again != "news" {
		t.Fatalf("repeat registerField = (%q, %v), want news", again, err)
	}
	if _, err := p.registerField(engine.KindSelect, "topic", []string{}, "news"); !errors.Is(err, errFieldClash) {
		t.Fatalf("kind clash err = %v, want errFieldClash", err)
	}
}

func TestHelperFunctionsBoundaries(t *testing.T) {
	if got := buildSlug("  a b v2 100  "); got != "a-b-v2-100" {
		t.Errorf("buildSlug = %q, want a-b-v2-100", got)
	}
	if !isEmpty(nil) {
		t.Error("isEmpty(nil) = false, want true")
	}
	if got := truncate(-5, "abc"); got != "abc" {
		t.Errorf("truncate(-5, abc) = %q, want abc", got)
	}
	if got := truncate(-1, "abc"); got != "c" {
		t.Errorf("truncate(-1, abc) = %q, want c", got)
	}
	if got := truncate(0, "abc"); got != "" {
		t.Errorf("truncate(0, abc) = %q, want empty", got)
	}
	if got := truncate(3, "abc"); got != "abc" {
		t.Errorf("truncate(3, abc) = %q, want abc", got)
	}
}

func TestSelectFuncSingleAndZeroOptions(t *testing.T) {
	r := New(nil)
	res, err := r.Render(t.Context(), "one", `{{select "mode" "only"}}`, engine.Data{})
	if err != nil || res.Text != "only" {
		t.Fatalf("single option select = (%q, %v), want only", res.Text, err)
	}
	if _, err := r.Render(t.Context(), "zero", `{{select "mode"}}`, engine.Data{}); !errors.Is(err, errNoOptions) {
		t.Fatalf("zero option select err = %v, want errNoOptions", err)
	}
}

func TestReplaceBoundaries(t *testing.T) {
	exact, err := replace("a", strings.Repeat("x", 1024), strings.Repeat("a", 1024))
	if err != nil || len(exact) != engine.MaxOutput {
		t.Fatalf("exact replace: len=%d err=%v", len(exact), err)
	}
	if _, err := replace("a", strings.Repeat("x", 1025), strings.Repeat("a", 1024)); !errors.Is(err, engine.ErrOutputTooLarge) {
		t.Fatalf("overflow replace err = %v, want ErrOutputTooLarge", err)
	}

	emptyRep := strings.Repeat("x", (engine.MaxOutput-4)/3)
	utf8Exact, err := replace("", emptyRep, "éé")
	if err != nil || len(utf8Exact) != engine.MaxOutput {
		t.Fatalf("empty old exact: len=%d err=%v", len(utf8Exact), err)
	}
	if _, err := replace("", strings.Repeat("x", (engine.MaxOutput-2)/3+1), "ab"); !errors.Is(err, engine.ErrOutputTooLarge) {
		t.Fatalf("empty old overflow err = %v, want ErrOutputTooLarge", err)
	}
}

func TestJoinBoundaries(t *testing.T) {
	if got, err := join(",", "scalar"); err != nil || got != "scalar" {
		t.Fatalf("join scalar = (%q, %v), want scalar", got, err)
	}
	if got, err := join(",", []string{}); err != nil || got != "" {
		t.Fatalf("join empty = (%q, %v), want empty", got, err)
	}
	sep := strings.Repeat(",", 100)
	exact, err := join(sep, []string{strings.Repeat("a", engine.MaxOutput-101), "b"})
	if err != nil || len(exact) != engine.MaxOutput {
		t.Fatalf("join exact: len=%d err=%v", len(exact), err)
	}
	if _, err := join(sep, []string{strings.Repeat("a", engine.MaxOutput-100), "b"}); !errors.Is(err, engine.ErrOutputTooLarge) {
		t.Fatalf("join overflow err = %v, want ErrOutputTooLarge", err)
	}
}

func TestBuildDictErrorsAndPairs(t *testing.T) {
	got, err := buildDict("a", 1, "b", 2)
	if err != nil || len(got) != 2 || got["a"] != 1 || got["b"] != 2 {
		t.Fatalf("buildDict = (%v, %v)", got, err)
	}
	if _, err := buildDict("only-key"); !errors.Is(err, errOddDict) {
		t.Fatalf("odd dict err = %v, want errOddDict", err)
	}
	if _, err := buildDict(42, "val"); !errors.Is(err, errBadKey) {
		t.Fatalf("bad key err = %v, want errBadKey", err)
	}
}

func TestNewUUIDVersionAndVariant(t *testing.T) {
	for range 32 {
		id, err := newUUID(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 36 {
			t.Fatalf("uuid %q len = %d, want 36", id, len(id))
		}
		if id[14] != '4' {
			t.Fatalf("uuid %q version char = %c, want 4", id, id[14])
		}
		if !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatalf("uuid %q variant char = %c, want 8/9/a/b", id, id[19])
		}
	}
}

func TestGuardDepthStoppedAndBranches(t *testing.T) {
	p := newPass(engine.Data{Entropy: rand.Reader}, nil, new(ids))
	p.stopped.Store(true)
	if _, err := p.tick(); !errors.Is(err, engine.ErrTooSlow) {
		t.Fatalf("stopped tick err = %v, want ErrTooSlow", err)
	}

	p = newPass(engine.Data{Entropy: rand.Reader}, nil, new(ids))
	for range maxDepth {
		if _, err := p.enter(); err != nil {
			t.Fatalf("enter within maxDepth failed: %v", err)
		}
	}
	if _, err := p.enter(); !errors.Is(err, errTooDeep) {
		t.Fatalf("enter over maxDepth err = %v, want errTooDeep", err)
	}
	if _, err := p.leave(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.leave(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.enter(); err != nil {
		t.Fatalf("enter after leave failed: %v", err)
	}

	for _, tmplText := range []string{
		`{{range .items}}a{{else}}b{{end}}`,
		`{{with .nonEmpty}}{{range .}}a{{end}}{{end}}`,
	} {
		tp := newPass(engine.Data{Entropy: rand.Reader}, nil, new(ids))
		tp.steps = maxSteps - 1
		parsed, err := template.New("g").Funcs(getFuncs(tp)).Parse(tmplText)
		if err != nil {
			t.Fatal(err)
		}
		guard(parsed)
		var out strings.Builder
		err = parsed.Execute(&out, map[string]any{"items": []int{}, "nonEmpty": []int{1}})
		if !errors.Is(err, engine.ErrTooSlow) {
			t.Errorf("template %q with maxSteps: err = %v, want ErrTooSlow", tmplText, err)
		}
	}
}

func TestFormatBoundaries(t *testing.T) {
	if got := pad(10); got != "10" {
		t.Errorf("pad(10) = %q, want 10", got)
	}
	if got := pad(9); got != "09" {
		t.Errorf("pad(9) = %q, want 09", got)
	}
	at11 := time.Date(2026, 3, 14, 11, 0, 0, 0, time.UTC)
	if got := getMeridiem(at11); got != "am" {
		t.Errorf("getMeridiem(11:00) = %q, want am", got)
	}
	at12 := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	if got := getMeridiem(at12); got != "pm" {
		t.Errorf("getMeridiem(12:00) = %q, want pm", got)
	}
}

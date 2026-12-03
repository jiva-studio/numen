package complete

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/edit"
)

type fixedDay string

func (d fixedDay) Execute() string { return string(d) }

func newTicker(t *testing.T, note string) (*SetListedTaskDone, func() string) {
	t.Helper()
	vault, w, set := setup(t, "Home.md", note)
	lock := ports.NewWriteLock()
	finder := edit.New(vault, w, discardStore{}, lock)
	return NewSetListedTaskDone(finder, set, fixedDay(today)), func() string { return content(t, vault, "Home.md") }
}

func TestTickingAListedTaskCompletesItOnTheDayOfTheClock(t *testing.T) {
	u, read := newTicker(t, "- [ ] water plants\n")

	result, err := u.Execute(t.Context(), ListedRequest{Path: "Home.md", Line: 1, ExpectedText: "water plants", IsDone: true})
	if err != nil {
		t.Fatal(err)
	}

	if result.Refusal != "" || result.Task.Path != "Home.md" || result.Task.Status != "done" {
		t.Errorf("result = %+v, want the done task of Home.md", result)
	}
	if got := read(); !strings.Contains(got, "- [x] water plants") || !strings.Contains(got, "done:"+today) {
		t.Errorf("note = %q, want a tick with done:%s", got, today)
	}
}

func TestATaskWhoseTextChangedIsNotFound(t *testing.T) {
	u, read := newTicker(t, "- [ ] water plants\n")

	_, err := u.Execute(t.Context(), ListedRequest{Path: "Home.md", Line: 1, ExpectedText: "feed cat", IsDone: true})

	found, isFindError := errors.AsType[FindError](err)
	if !isFindError || !errors.Is(found, edit.ErrChanged) {
		t.Fatalf("error = %v, want a FindError of ErrChanged", err)
	}
	if read() != "- [ ] water plants\n" {
		t.Errorf("note = %q, want it unchanged", read())
	}
}

func TestAListedTaskNeedsItsExpectedText(t *testing.T) {
	u, _ := newTicker(t, "- [ ] water plants\n")

	_, err := u.Execute(t.Context(), ListedRequest{Path: "Home.md", Line: 1, IsDone: true})

	if !errors.Is(err, edit.ErrNoExpected) {
		t.Fatalf("error = %v, want ErrNoExpected", err)
	}
}

func TestUntickingAnOpenListedTaskIsRefused(t *testing.T) {
	u, _ := newTicker(t, "- [ ] water plants\n")

	result, err := u.Execute(t.Context(), ListedRequest{Path: "Home.md", Line: 1, ExpectedText: "water plants", IsDone: false})
	if err != nil {
		t.Fatal(err)
	}

	if result.Refusal != RefusalNotDone {
		t.Errorf("refusal = %q, want %q", result.Refusal, RefusalNotDone)
	}
}

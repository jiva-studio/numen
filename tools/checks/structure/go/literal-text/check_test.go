package literaltext

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

const failureType = `package app

import (
	"errors"
	"fmt"
)

type Failure struct {
	Message string
	Params  map[string]string
}

type Kind string

type Status struct {
	IsReachable bool
	StopReason  string
	Kind        Kind
	Params      map[string]string
}

type Entry struct{ Message string }

func NewFailure(message string) *Failure { return &Failure{Message: message} }

func NewStatus(isReachable bool, why string) Status {
	return Status{IsReachable: isReachable, StopReason: why}
}
`

func getFindings(t *testing.T, body string) ([]string, int) {
	t.Helper()
	dir := load.WriteFiles(t, map[string]string{"app/app.go": failureType + body})
	found, checked := getLiteralTexts(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."))
	names := make([]string, len(found))
	for i, one := range found {
		names[i] = filepath.Base(one.Position) + " " + one.Name
	}
	return names, checked
}

func TestLiteralTextRule_RejectsASentenceInAStringOfATypeWithParams(t *testing.T) {
	got, _ := getFindings(t, `
const noVault = "no vault is open"

func list(name string, last *Failure, status *Status) []any {
	last.Message = "the disk is full"
	status.StopReason = "the server refused"
	return []any{
		Failure{Message: "the note changed"},
		&Failure{Message: noVault},
		[]*Failure{{"no note at " + name, nil}},
		Failure{Message: fmt.Sprintf("no note at %s", name)},
		NewFailure("path required"),
		Status{StopReason: "the sync is stopped"},
		NewStatus(false, "the server does not answer"),
		errors.New("closed"),
	}
}
`)
	want := []string{
		"app.go:33 Message", "app.go:34 StopReason", "app.go:36 Message", "app.go:37 Message", "app.go:38 Message", "app.go:39 Message",
		"app.go:40 message", "app.go:41 StopReason", "app.go:42 why",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rejected %v, want %v", got, want)
	}
}

func TestLiteralTextRule_AcceptsKeysNamesAndTypesWithoutParams(t *testing.T) {
	got, checked := getFindings(t, `
func list(name string, err error) []any {
	return []any{
		Failure{Message: "error.noNote", Params: map[string]string{"path": "a note"}},
		Failure{Message: "Numen Compute"},
		Status{StopReason: "health.rejected", Kind: "not a text"},
		NewFailure(err.Error()),
		NewFailure("reasoning." + name),
		Entry{Message: fmt.Sprintf("the plugin %s started", name)},
		errors.New("closed"),
	}
}
`)
	if len(got) != 0 || checked != 7 {
		t.Errorf("rejected %v of %d texts, want none of 7", got, checked)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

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

type Entry struct{ Message string }

func NewFailure(message string) *Failure { return &Failure{Message: message} }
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

func TestLiteralTextRule_RejectsASentenceInATextOfATypeWithParams(t *testing.T) {
	got, _ := getFindings(t, `
const noVault = "no vault is open"

func list(name string, last *Failure) []any {
	last.Message = "the disk is full"
	return []any{
		Failure{Message: "the note changed"},
		&Failure{Message: noVault},
		[]*Failure{{"no note at " + name, nil}},
		Failure{Message: fmt.Sprintf("no note at %s", name)},
		NewFailure("path required"),
		errors.New("closed"),
	}
}
`)
	want := []string{
		"app.go:20 Message", "app.go:22 Message", "app.go:23 Message", "app.go:24 Message", "app.go:25 Message", "app.go:26 message",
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
		NewFailure(err.Error()),
		NewFailure("reasoning." + name),
		Entry{Message: fmt.Sprintf("the plugin %s started", name)},
		errors.New("closed"),
	}
}
`)
	if len(got) != 0 || checked != 5 {
		t.Errorf("rejected %v of %d texts, want none of 5", got, checked)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

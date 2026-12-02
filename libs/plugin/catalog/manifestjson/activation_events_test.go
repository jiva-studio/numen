package manifestjson_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

const scansHead = `{"id":"org.example.scans","name":"Scans","version":"1.0.0","backend":{"entrypoint":"bin/scans"},` +
	`"settings":[{"key":"recognizeAutomatically","type":"boolean","title":"Recognize automatically","default":false}],"activationEvents":`

func TestAnActivationEventIsReadWithItsCondition(t *testing.T) {
	m, err := manifestjson.Read(strings.NewReader(scansHead + `[
		{"event":"onFilesChanged:application/pdf","when":"config.org.example.scans.recognizeAutomatically == true"},
		{"event":"onFilesChanged:text/markdown"}]}`))
	if err != nil {
		t.Fatal(err)
	}

	want := []manifest.ActivationEvent{
		{Event: "onFilesChanged:application/pdf", When: "config.org.example.scans.recognizeAutomatically == true"},
		{Event: "onFilesChanged:text/markdown"},
	}
	if !reflect.DeepEqual(m.ActivationEvents, want) {
		t.Errorf("activation events = %+v, want %+v", m.ActivationEvents, want)
	}
}

func TestAnActivationEventWrittenAsAPlainNameIsRefused(t *testing.T) {
	if _, err := manifestjson.Read(strings.NewReader(scansHead + `["onFilesChanged:application/pdf"]}`)); err == nil {
		t.Error("a plain name is read as an activation event")
	}
}

func TestAnActivationConditionThatDoesNotParseIsRefused(t *testing.T) {
	for name, condition := range map[string]string{
		"an undeclared variable":        "target.isScan",
		"a variable of the target":      "target.isNote",
		"an expression that is no bool": "config.org.example.scans.recognizeAutomatically",
	} {
		_, err := manifestjson.Read(strings.NewReader(scansHead + `[{"event":"onFilesChanged:application/pdf","when":"` + condition + `"}]}`))
		if !errors.Is(err, manifest.ErrInvalidActivationEvent) {
			t.Errorf("%s: got %v, want ErrInvalidActivationEvent", name, err)
		}
	}
}

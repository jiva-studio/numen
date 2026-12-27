package service_test

import (
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
)

func getOutputProperties(t *testing.T, s *session, name string) map[string]any {
	t.Helper()
	for _, info := range s.list(t) {
		if info.GetName() != name {
			continue
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(info.GetOutputSchema(), &schema); err != nil {
			t.Fatalf("output schema of %s: %v in %s", name, err, info.GetOutputSchema())
		}
		return schema.Properties
	}
	t.Fatalf("no tool %s is registered", name)
	return nil
}

func TestCardWriteToolSchemasNameTheTotalKey(t *testing.T) {
	s, _ := newSession(t, vault())
	for _, name := range []string{
		"card_add", "card_edit", "card_value_remove", "card_remove",
		"card_section_add", "card_section_rename", "card_section_remove", "card_model_edit",
	} {
		properties := getOutputProperties(t, s, name)
		for _, key := range []string{"path", "fingerprint", "total"} {
			if _, ok := properties[key]; !ok {
				t.Errorf("the output schema of %s has no key %q: %v", name, key, properties)
			}
		}
		if _, ok := properties["cards"]; ok {
			t.Errorf("the output schema of %s has the key cards: %v", name, properties)
		}
	}
}

func TestTheCardToolTextsFollowTheRules(t *testing.T) {
	s, _ := newSession(t, vault())
	toolstest.CheckTexts(t, s.registry)
}

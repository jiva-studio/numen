package chataddress_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chataddress"
)

func TestFormatNamesTheChatOrTheMessage(t *testing.T) {
	data, err := os.ReadFile("testdata/addresses.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Href      string `json:"href"`
		Kind      string `json:"kind"`
		ChatID    string `json:"chatId"`
		MessageID string `json:"messageId"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, one := range cases {
		if one.Kind != "chat" {
			continue
		}
		t.Run(one.Href, func(t *testing.T) {
			got, err := chataddress.Format(strings.ToUpper(one.ChatID), strings.ToUpper(one.MessageID))
			if err != nil || got != strings.ToLower(one.Href) {
				t.Errorf("got %q, %v, want %q", got, err, strings.ToLower(one.Href))
			}
		})
	}
}

func TestFormatRejectsAnInvalidIdentifier(t *testing.T) {
	const id = "a0bc98ef-5049-4a38-8ce4-67c774afa801"
	for _, one := range [][2]string{{"", ""}, {"../", ""}, {id, "bad"}, {id, id + "/extra"}, {id + "?x", id}} {
		if got, err := chataddress.Format(one[0], one[1]); err == nil || got != "" {
			t.Errorf("got %q, %v, want an error and no address", got, err)
		}
	}
}

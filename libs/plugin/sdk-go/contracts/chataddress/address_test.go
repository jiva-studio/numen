package chataddress_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chataddress"
)

func TestSharedChatAddresses(t *testing.T) {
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
		t.Run(one.Href, func(t *testing.T) {
			want := chataddress.Address{Kind: chataddress.Kind(one.Kind), ChatID: one.ChatID, MessageID: one.MessageID}
			if got := chataddress.Parse(one.Href); got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if want.Kind != chataddress.Chat {
				return
			}
			got, err := chataddress.Format(strings.ToUpper(one.ChatID), strings.ToUpper(one.MessageID))
			if err != nil || got != strings.ToLower(strings.TrimSpace(one.Href)) {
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

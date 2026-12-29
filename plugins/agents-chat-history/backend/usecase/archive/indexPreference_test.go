package archive_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func TestSearchPreferenceDoesNotAffectArchiveOrReviveOldResults(t *testing.T) {
	_, store, clock := createArchive()
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	first := vaults.GetSearchPreference()
	if !vaults.CanPublish(first) {
		t.Fatal("search should be enabled by default")
	}
	vaults.Configure(map[string]string{"searchEnabled": "false"})
	if vaults.CanPublish(first) || vaults.CanPublish(vaults.GetSearchPreference()) {
		t.Fatal("disabled search published results")
	}
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	list, err := a.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 1 {
		t.Fatalf("archive: %+v, %v", list, err)
	}
	vaults.Configure(map[string]string{"searchEnabled": "true"})
	if vaults.CanPublish(first) || !vaults.CanPublish(vaults.GetSearchPreference()) {
		t.Fatal("an earlier search survived a change of consent")
	}
}

func TestSearchPreferenceKeepsDisabledStateOnPartialConfiguration(t *testing.T) {
	_, _, clock := createArchive()
	vaults := archive.NewVaults(func(string) ports.Records { return ports.Records{} }, clock)
	vaults.Configure(map[string]string{"searchEnabled": "false"})
	disabled := vaults.GetSearchPreference()
	vaults.Configure(map[string]string{})
	if got := vaults.GetSearchPreference(); got != disabled || got.IsEnabled {
		t.Fatalf("partial update changed the switch: %+v", got)
	}
	vaults.Configure(map[string]string{"searchEnabled": "invalid"})
	if vaults.GetSearchPreference().IsEnabled {
		t.Fatal("invalid configuration enabled search")
	}
}

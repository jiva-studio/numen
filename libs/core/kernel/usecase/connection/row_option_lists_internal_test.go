package connection

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
)

type optionListStore struct {
	lists []connection.OptionList
}

func (s *optionListStore) ReadOptionLists(string) ([]connection.OptionList, bool) {
	return s.lists, true
}

func (s *optionListStore) WriteOptionLists(_ string, lists []connection.OptionList) {
	s.lists = lists
}

func TestOptionListsMatchRequestAndConnectionState(t *testing.T) {
	stored := connection.OptionList{
		ConnectionID: "work", Field: "model", Revision: 2, PluginVersion: "1",
		GrantRevision: "a", Fields: map[string]string{"region": "east"},
		Options: []modelcall.Option{{Value: "atlas"}},
	}
	store := &optionListStore{lists: []connection.OptionList{stored}}
	lists := NewLists(store, nil)
	got, ok := lists.get("provider", stored)
	if !ok || len(got) != 1 {
		t.Fatalf("get = %v, %v, want atlas", got, ok)
	}
	got[0].Value = "other"
	if stored.Options[0].Value != "atlas" {
		t.Error("editing the result changed the cached option")
	}
	for name, change := range map[string]func(*connection.OptionList){
		"connection": func(q *connection.OptionList) { q.ConnectionID = "home" },
		"field":      func(q *connection.OptionList) { q.Field = "region" },
		"grant":      func(q *connection.OptionList) { q.GrantRevision = "b" },
		"fields":     func(q *connection.OptionList) { q.Fields = map[string]string{"region": "west"} },
	} {
		t.Run(name, func(t *testing.T) {
			asked := stored
			change(&asked)
			if _, ok := lists.get("provider", asked); ok {
				t.Error("matched a different request or state")
			}
			if _, ok := lists.getOutdatedList("provider", asked); ok {
				t.Error("matched a different request or state as outdated")
			}
		})
	}
	asked := stored
	asked.PluginVersion = "2"
	if _, ok := lists.get("provider", asked); ok {
		t.Error("matched an earlier plugin version")
	}
	if _, ok := lists.getOutdatedList("provider", asked); !ok {
		t.Error("missing outdated list after plugin update")
	}
	store.lists[0].Options = nil
	if _, ok := lists.getOutdatedList("provider", asked); ok {
		t.Error("returned an empty outdated list")
	}
}

func TestOptionListsReplaceOnlyTheAffectedConnection(t *testing.T) {
	store := &optionListStore{}
	lists := NewLists(store, nil)
	work := connection.OptionList{ConnectionID: "work", Field: "model", Revision: 2}
	home := connection.OptionList{ConnectionID: "home", Field: "model", Revision: 3}
	lists.put("provider", home)
	lists.put("provider", work)
	lists.put("provider", work)
	other := work
	other.Field = "region"
	lists.put("provider", other)
	if len(store.lists) != 3 {
		t.Fatalf("lists = %v, want three distinct requests", store.lists)
	}
	work.Revision++
	lists.put("provider", work)
	lists.put("provider", other)
	if len(store.lists) != 2 || store.lists[0].ConnectionID != "home" || store.lists[1].Revision != work.Revision {
		t.Errorf("lists = %v, want home and the latest work request", store.lists)
	}
}

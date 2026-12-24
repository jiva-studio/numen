package source

import "testing"

func TestPluginPathRoundTrip(t *testing.T) {
	key := PluginKey{Owner: "md.numen.agents.chat.history", Collection: "chats", GroupID: "group-1", SourceID: "source-1"}
	path, err := BuildPluginPath(key)
	if err != nil || path != "/plugin/md.numen.agents.chat.history/chats/group-1/source-1" {
		t.Fatalf("path %q, error %v", path, err)
	}
	got, ok := ParsePluginPath(path)
	if !ok || got != key {
		t.Fatalf("decoded key %+v, valid %v", got, ok)
	}
}

func TestPluginPathRejectsInvalidComponents(t *testing.T) {
	for _, id := range []string{"", ".", "..", "../group", "a/b", "a\\b", "%2F", "a\x00b"} {
		key := PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "group", SourceID: id}
		if _, err := BuildPluginPath(key); err == nil {
			t.Fatalf("accepted key %+v", key)
		}
		if _, ok := ParsePluginPath("/plugin/md.numen.test/texts/group/" + id); ok {
			t.Fatalf("accepted component %q", id)
		}
	}
	if _, ok := ParsePluginPath("plugin/md.numen.test/texts/group/source"); ok {
		t.Fatal("accepted a relative file path")
	}
}

package container

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
)

func TestSourceAccessFollowsTheActivePlugin(t *testing.T) {
	t.Parallel()
	absent := vaultwiring.GetSourceAccess(nil)
	if absent.SearchSource != nil || absent.Watcher != nil || absent.Queries != nil || absent.FloorHint != nil {
		t.Fatal("the absent source supplied a plugin capability")
	}
	source := &sourcebridge.Source{}
	active := vaultwiring.GetSourceAccess(source)
	if active.SearchSource != source || active.Watcher != source || active.Queries != source || active.FloorHint == nil {
		t.Fatal("the opened source did not supply every plugin capability")
	}
}

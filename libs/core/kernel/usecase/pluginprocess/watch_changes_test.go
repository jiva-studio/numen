package pluginprocess_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginprocess"
)

func getNextList(lists <-chan plugin.ProcessList) (plugin.ProcessList, bool) {
	select {
	case list, isOpen := <-lists:
		return list, isOpen
	default:
		return plugin.ProcessList{}, false
	}
}

func TestAChangeThatKeepsTheListSendsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		maps := plugin.Process{PluginID: mapsID, StartTime: getStartTime(), LastUseTime: getStartTime(), LeaseCount: 1}
		p := newProcesses(maps)
		lists := startWatch(t, p, newHealth())
		synctest.Wait()
		if _, isSent := getNextList(lists); !isSent {
			t.Fatal("no first list")
		}

		p.set(maps)
		synctest.Wait()
		if list, isSent := getNextList(lists); isSent {
			t.Fatalf("an unchanged list was sent again: %+v", list)
		}

		p.set(maps, plugin.Process{PluginID: atlasID, StartTime: getStartTime(), LastUseTime: getStartTime(), LeaseCount: 1})
		synctest.Wait()
		if list, isSent := getNextList(lists); !isSent || len(list.Processes) != 2 {
			t.Fatalf("list %+v sent %v, want the list with the atlas", list, isSent)
		}
	})
}

func TestTheWatchEndsWhenTheHealthItemsEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHealth()
		clock := getClock()
		watch := pluginprocess.NewWatchProcesses(newProcesses(), h, getNames(), nil, clock)
		lists := watch.Execute(t.Context())
		synctest.Wait()
		if _, isSent := getNextList(lists); !isSent {
			t.Fatal("no first list")
		}

		close(h.items)
		clock.Advance(time.Second)
		synctest.Wait()

		select {
		case list, isOpen := <-lists:
			if isOpen {
				t.Fatalf("a list %+v arrived after the health items ended", list)
			}
		default:
			t.Fatal("the lists were not closed after the health items ended")
		}
	})
}

// Package healthlist holds the health items of every plugin in memory, for the adapters that report them and the windows that list them.
package healthlist

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// List is the health items of every plugin, in memory. It outlives the processes of the plugins:
// an idle stop keeps the items, and only clearing a plugin removes them. It is safe to use from
// several goroutines.
type List struct {
	mu      sync.Mutex
	items   map[itemID]plugin.HealthItem
	order   []itemID
	waiting []chan []plugin.HealthItem
}

type itemID struct {
	pluginID string
	key      string
}

// NewList returns an empty list.
func NewList() *List { return &List{items: map[itemID]plugin.HealthItem{}} }

// Set puts the item in the list, or replaces the one of the plugin under its key. Items are listed in
// the order they were first set.
func (s *List) Set(item plugin.HealthItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setLocked(item)
}

// SetWithin sets the item as Set does unless it is a new key of a plugin that reported maxKeys items of
// its own already, and reports whether it set it. The items of the core are not counted.
func (s *List) SetWithin(item plugin.HealthItem, maxKeys int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, isListed := s.items[itemID{pluginID: item.PluginID, key: item.Key}]; !isListed && s.countOwnLocked(item.PluginID) >= maxKeys {
		return false
	}
	s.setLocked(item)
	return true
}

func (s *List) setLocked(item plugin.HealthItem) {
	id := itemID{pluginID: item.PluginID, key: item.Key}
	previous, isListed := s.items[id]
	if isListed && plugin.IsSameHealthItem(previous, item) {
		return
	}
	if !isListed {
		s.order = append(s.order, id)
	}
	s.items[id] = plugin.CloneHealthItem(item)
	s.notifyLocked()
}

func (s *List) countOwnLocked(pluginID string) int {
	count := 0
	for id := range s.items {
		if id.pluginID == pluginID && !plugin.IsCoreHealthKey(id.key) {
			count++
		}
	}
	return count
}

// Remove takes the item of the plugin under the key out of the list.
func (s *List) Remove(pluginID, key string) {
	s.removeWhere(func(id itemID) bool { return id.pluginID == pluginID && id.key == key })
}

// RemovePlugin takes every item of the plugin out of the list.
func (s *List) RemovePlugin(pluginID string) {
	s.removeWhere(func(id itemID) bool { return id.pluginID == pluginID })
}

// RemoveAll empties the list.
func (s *List) RemoveAll() {
	s.removeWhere(func(itemID) bool { return true })
}

// ListItems returns the items of every plugin.
func (s *List) ListItems() []plugin.HealthItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listItemsLocked()
}

// Watch returns the list now and every time it changes, until the context ends. A listener that is not
// keeping up is given the newest list and not a queue of old ones.
func (s *List) Watch(ctx context.Context) <-chan []plugin.HealthItem {
	watcher := make(chan []plugin.HealthItem, 1)
	s.mu.Lock()
	s.waiting = append(s.waiting, watcher)
	watcher <- s.listItemsLocked()
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.waiting = slices.DeleteFunc(s.waiting, func(one chan []plugin.HealthItem) bool { return one == watcher })
		close(watcher)
	}()
	return watcher
}

func (s *List) removeWhere(isRemoved func(itemID) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.items)
	maps.DeleteFunc(s.items, func(id itemID, _ plugin.HealthItem) bool { return isRemoved(id) })
	if len(s.items) == count {
		return
	}
	s.order = slices.DeleteFunc(s.order, isRemoved)
	s.notifyLocked()
}

func (s *List) listItemsLocked() []plugin.HealthItem {
	out := make([]plugin.HealthItem, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, plugin.CloneHealthItem(s.items[id]))
	}
	return out
}

func (s *List) notifyLocked() {
	list := s.listItemsLocked()
	for _, watcher := range s.waiting {
		select {
		case <-watcher:
		default:
		}
		select {
		case watcher <- list:
		default:
		}
	}
}

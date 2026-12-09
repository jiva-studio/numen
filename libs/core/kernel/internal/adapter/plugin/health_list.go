package plugin

import (
	"context"
	"maps"
	"slices"
	"sync"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// HealthList is the health items of every plugin, in memory. It outlives the processes of the plugins:
// an idle stop keeps the items, and only clearing a plugin removes them. It is safe to use from
// several goroutines.
type HealthList struct {
	mu      sync.Mutex
	items   map[healthItemID]plugindomain.HealthItem
	order   []healthItemID
	waiting []chan []plugindomain.HealthItem
}

type healthItemID struct {
	pluginID string
	key      string
}

// NewHealthList returns an empty list.
func NewHealthList() *HealthList {
	return &HealthList{items: map[healthItemID]plugindomain.HealthItem{}}
}

// Set puts the item in the list, or replaces the one of the plugin under its key. Items are listed in
// the order they were first set.
func (s *HealthList) Set(item plugindomain.HealthItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setLocked(item)
}

// SetWithin sets the item as Set does unless it is a new key of a plugin that reported maxKeys items of
// its own already, and reports whether it set it. A new error past the limit takes the place of the
// oldest warning of the plugin, and is refused only when every item of the plugin is an error. The items
// of the core are not counted.
func (s *HealthList) SetWithin(item plugindomain.HealthItem, maxKeys int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, isListed := s.items[healthItemID{pluginID: item.PluginID, key: item.Key}]; !isListed && s.countOwnLocked(item.PluginID) >= maxKeys {
		warning, hasWarning := s.findOldestWarningLocked(item.PluginID)
		if item.Severity != plugindomain.HealthError || !hasWarning {
			return false
		}
		delete(s.items, warning)
		s.order = slices.DeleteFunc(s.order, func(id healthItemID) bool { return id == warning })
	}
	s.setLocked(item)
	return true
}

func (s *HealthList) findOldestWarningLocked(pluginID string) (healthItemID, bool) {
	for _, id := range s.order {
		if id.pluginID == pluginID && !plugindomain.IsCoreHealthKey(id.key) && s.items[id].Severity == plugindomain.HealthWarning {
			return id, true
		}
	}
	return healthItemID{}, false
}

func (s *HealthList) setLocked(item plugindomain.HealthItem) {
	id := healthItemID{pluginID: item.PluginID, key: item.Key}
	previous, isListed := s.items[id]
	if isListed && plugindomain.IsSameHealthItem(previous, item) {
		return
	}
	if !isListed {
		s.order = append(s.order, id)
	}
	s.items[id] = plugindomain.CloneHealthItem(item)
	s.notifyLocked()
}

func (s *HealthList) countOwnLocked(pluginID string) int {
	count := 0
	for id := range s.items {
		if id.pluginID == pluginID && !plugindomain.IsCoreHealthKey(id.key) {
			count++
		}
	}
	return count
}

// Remove takes the item of the plugin under the key out of the list.
func (s *HealthList) Remove(pluginID, key string) {
	s.removeWhere(func(id healthItemID) bool { return id.pluginID == pluginID && id.key == key })
}

// RemovePlugin takes every item of the plugin out of the list.
func (s *HealthList) RemovePlugin(pluginID string) {
	s.removeWhere(func(id healthItemID) bool { return id.pluginID == pluginID })
}

// RemoveAll empties the list.
func (s *HealthList) RemoveAll() {
	s.removeWhere(func(healthItemID) bool { return true })
}

// ListItems returns the items of every plugin.
func (s *HealthList) ListItems() []plugindomain.HealthItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listItemsLocked()
}

// Watch returns the list now and every time it changes, until the context ends. A listener that is not
// keeping up is given the newest list and not a queue of old ones.
func (s *HealthList) Watch(ctx context.Context) <-chan []plugindomain.HealthItem {
	watcher := make(chan []plugindomain.HealthItem, 1)
	s.mu.Lock()
	s.waiting = append(s.waiting, watcher)
	watcher <- s.listItemsLocked()
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.waiting = slices.DeleteFunc(s.waiting, func(one chan []plugindomain.HealthItem) bool { return one == watcher })
		close(watcher)
	}()
	return watcher
}

func (s *HealthList) removeWhere(isRemoved func(healthItemID) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.items)
	maps.DeleteFunc(s.items, func(id healthItemID, _ plugindomain.HealthItem) bool { return isRemoved(id) })
	if len(s.items) == count {
		return
	}
	s.order = slices.DeleteFunc(s.order, isRemoved)
	s.notifyLocked()
}

func (s *HealthList) listItemsLocked() []plugindomain.HealthItem {
	out := make([]plugindomain.HealthItem, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, plugindomain.CloneHealthItem(s.items[id]))
	}
	return out
}

func (s *HealthList) notifyLocked() {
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

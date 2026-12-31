// Package healthlist keeps the health reports of the plugins of a running core.
package healthlist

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
	cleared []healthItemID
	waiting []healthWatcher
}

type healthWatcher struct {
	updates       chan []plugindomain.HealthItem
	includeClears bool
}

// The latest confirmations are available to a window that starts watching after the plugin.
const maxClearedKeys = 256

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

// SetWithin sets the item as Set does when plugindomain.GetHealthAdmission admits it next to the items the
// plugin reported, removes the item it replaces, and reports whether it set it. The items of the core are not
// counted.
func (s *HealthList) SetWithin(item plugindomain.HealthItem, maxKeys int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	admission := plugindomain.GetHealthAdmission(s.listOwnLocked(item.PluginID), item, maxKeys)
	if !admission.IsAdmitted {
		return false
	}
	if admission.ReplacedKey != "" {
		replaced := healthItemID{pluginID: item.PluginID, key: admission.ReplacedKey}
		delete(s.items, replaced)
		s.order = slices.DeleteFunc(s.order, func(id healthItemID) bool { return id == replaced })
	}
	s.setLocked(item)
	return true
}

func (s *HealthList) listOwnLocked(pluginID string) []plugindomain.HealthItem {
	var own []plugindomain.HealthItem
	for _, id := range s.order {
		if id.pluginID == pluginID && !plugindomain.IsCoreHealthKey(id.key) {
			own = append(own, s.items[id])
		}
	}
	return own
}

func (s *HealthList) setLocked(item plugindomain.HealthItem) {
	id := healthItemID{pluginID: item.PluginID, key: item.Key}
	s.cleared = slices.DeleteFunc(s.cleared, func(one healthItemID) bool { return one == id })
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

// Remove takes the item of the plugin under the key out of the list.
func (s *HealthList) Remove(pluginID, key string) {
	if plugindomain.IsCoreHealthKey(key) {
		s.removeWhere(func(id healthItemID) bool { return id.pluginID == pluginID && id.key == key })
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := healthItemID{pluginID: pluginID, key: key}
	if slices.Contains(s.cleared, id) {
		return
	}
	delete(s.items, id)
	s.order = slices.DeleteFunc(s.order, func(one healthItemID) bool { return one == id })
	s.cleared = append(s.cleared, id)
	if len(s.cleared) > maxClearedKeys {
		s.cleared = s.cleared[1:]
	}
	s.notifyLocked()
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
	return s.watch(ctx, false)
}

// WatchReports includes the keys explicitly cleared by each plugin as HealthOK.
func (s *HealthList) WatchReports(ctx context.Context) <-chan []plugindomain.HealthItem {
	return s.watch(ctx, true)
}

func (s *HealthList) watch(ctx context.Context, includeClears bool) <-chan []plugindomain.HealthItem {
	watcher := healthWatcher{updates: make(chan []plugindomain.HealthItem, 1), includeClears: includeClears}
	s.mu.Lock()
	s.waiting = append(s.waiting, watcher)
	watcher.updates <- s.snapshotLocked(includeClears)
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.waiting = slices.DeleteFunc(s.waiting, func(one healthWatcher) bool { return one == watcher })
		close(watcher.updates)
	}()
	return watcher.updates
}

func (s *HealthList) removeWhere(isRemoved func(healthItemID) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.items) + len(s.cleared)
	maps.DeleteFunc(s.items, func(id healthItemID, _ plugindomain.HealthItem) bool { return isRemoved(id) })
	s.cleared = slices.DeleteFunc(s.cleared, isRemoved)
	if len(s.items)+len(s.cleared) == count {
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

func (s *HealthList) snapshotLocked(includeClears bool) []plugindomain.HealthItem {
	list := s.listItemsLocked()
	if includeClears {
		for _, id := range s.cleared {
			list = append(list, plugindomain.HealthItem{PluginID: id.pluginID, Key: id.key, Severity: plugindomain.HealthOK})
		}
	}
	return list
}

func (s *HealthList) notifyLocked() {
	for _, watcher := range s.waiting {
		select {
		case <-watcher.updates:
		default:
		}
		select {
		case watcher.updates <- s.snapshotLocked(watcher.includeClears):
		default:
		}
	}
}

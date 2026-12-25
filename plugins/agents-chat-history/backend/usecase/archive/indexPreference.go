package archive

// SearchPreference identifies the search setting in force when work begins.
type SearchPreference struct {
	IsEnabled bool
	Revision  uint64
}

// Configure applies the history settings the host sends at startup and after a change.
func (v *Vaults) Configure(values map[string]string) {
	raw, exists := values["searchEnabled"]
	if !exists {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.isClosed() {
		return
	}
	enabled := raw == "true"
	if enabled != v.search.IsEnabled {
		v.search.IsEnabled = enabled
		v.search.Revision++
		for _, q := range v.queues {
			q.configure(v.search)
		}
	}
}

func (q *publicationQueue) configure(preference SearchPreference) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.isEnabled = preference.IsEnabled
	if !preference.IsEnabled && q.clearStatus != clearInProgress {
		q.clearStatus = clearPending
	}
	q.setGeneration(0)
}

// GetSearchPreference returns the current search scope for the device.
func (v *Vaults) GetSearchPreference() SearchPreference {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.search
}

// CanPublish checks the original search decision against the live setting.
func (v *Vaults) CanPublish(start SearchPreference) bool {
	return start.IsEnabled && v.GetSearchPreference() == start
}

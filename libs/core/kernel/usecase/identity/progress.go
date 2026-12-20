package identity

// Progress keeps in memory what the identity use cases have in progress: the pending join of a restored identity to a chain of an
// identity:link plugin and the words made for the identity being created. The use cases of the windows and of the
// plugins of one installation share one.
type Progress struct {
	restores restoreHold
	pending  restoreReader
	created  wordsHold
	gate     CreateGate
	changes  changeSource
}

// NewProgress returns a progress with no restore.
func NewProgress() *Progress { return NewProgressWithGate(NewCreateGate()) }

// NewProgressWithGate returns a progress with no restore whose use cases create the identity one at a time through
// gate.
func NewProgressWithGate(gate CreateGate) *Progress {
	signal := &changeSignal{}
	store := newPendingStore(signal)
	return &Progress{restores: store, pending: store, gate: gate, created: &generatedWords{}, changes: signal}
}

// NotifyChange tells the listeners that the identity may have changed without a use case, as when the key store is replaced.
func (p *Progress) NotifyChange() { p.changes.notify() }

// OnChange sets a function that is called when the record of the identity is written or deleted, or the restore in
// progress changes. It is called while a lock is held, so it returns at once and calls no identity use case.
func (p *Progress) OnChange(listener func()) { p.changes.subscribe(listener) }

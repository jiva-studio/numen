package protocol

// Store cleanup is a host-only exchange with the authenticated backends.
// The owner fences its writes before the host invalidates dependent state.
const (
	PrepareStoreDelete = "/internal/store/prepare"
	InvalidateStore    = "/internal/store/invalidate"
	FinishStoreDelete  = "/internal/store/finish"
	StoreOwnerHeader   = "Numen-Store-Owner"
)

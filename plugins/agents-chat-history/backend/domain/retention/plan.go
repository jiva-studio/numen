package retention

import "slices"

// Plan is what a proposed policy deletes from the chats at one revision of their catalog.
type Plan struct {
	Current  Policy
	Proposed Policy
	Revision uint64
	Expired  []string
}

// IsEqual reports whether both plans replace the same policy with the same one and delete the same chats.
func (p Plan) IsEqual(other Plan) bool {
	return p.Current == other.Current && p.Proposed == other.Proposed && p.Revision == other.Revision &&
		slices.Equal(p.Expired, other.Expired)
}

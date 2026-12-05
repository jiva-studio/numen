package resultcache

// Order is how the results of a run are ordered: OrderReranked when a reranking service ordered them,
// OrderFused when the scores of the query did.
type Order string

const (
	OrderReranked Order = "reranked"
	OrderFused    Order = "fused"
)

// Place is a place in a source: a page of a PDF, a position or range in a recording, or a position in
// an EPUB.
type Place struct {
	Page            int
	PositionSeconds *float64
	EndSeconds      *float64
	CFI             string
	Chapter         string
}

// Result is one result of a run: a passage of a file, or a whole file with IsWholeFile set. Line counts
// from 1.
type Result struct {
	Path        string
	Title       string
	Kind        string
	Place       *Place
	Text        string
	Start       int
	Length      int
	Line        int
	URI         string
	Score       *float64
	IsWholeFile bool
}

// Problem is one problem of a query. Line and Column count from 1. EndLine and EndColumn are the last character
// of a problem that covers more than one, else zero.
type Problem struct {
	Line      int
	Column    int
	EndLine   int
	EndColumn int
	Message   string
}

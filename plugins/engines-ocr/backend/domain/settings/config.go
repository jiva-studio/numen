// Package settings holds what the plugin recognizes a page with: the layout, detection and recognition
// models, their numbers and the defaults of each.
package settings

// Config holds settings for recognizing scanned pages.
type Config struct {
	Runtime        string                               `json:"runtime"`
	Dir            string                               `json:"dir"`
	ShouldDownload bool                                 `json:"download"`
	Layout         LayoutModel                          `json:"layout"`
	Detect         DetectModel                          `json:"detect"`
	Recognize      RecognizerModel                      `json:"recognize"`
	Regions        RegionKinds                          `json:"regions"`
	Compute        Compute                              `json:"-"`
	ReportProgress func(what string, done, total int64) `json:"-"`
}

// Region labels the layout model assigns.
const (
	LabelDocTitle       = "doc_title"
	LabelParagraphTitle = "paragraph_title"
	LabelText           = "text"
)

// LayoutModel divides a page into its parts and puts them in reading order.
type LayoutModel struct {
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Labels  []string `json:"labels"`
	Minimum float32  `json:"minimum"`
	Overlap float64  `json:"overlap"`
	Margin  int      `json:"margin"`
}

// DetectModel finds the lines one part holds.
type DetectModel struct {
	Name    string  `json:"name"`
	Path    string  `json:"path"`
	MaxSide int     `json:"maxSide"`
	Expand  int     `json:"expand"`
	Minimum float32 `json:"minimum"`
}

// RecognizerModel configures the model that recognizes the text of a line.
type RecognizerModel struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Dict    string `json:"dict"`
	Classes int64  `json:"classes"`
	DPI     int    `json:"dpi"`
	Height  int    `json:"height"`
	Jobs    int    `json:"jobs"`
	Threads int    `json:"threads"`
}

// RegionKinds classifies page regions as body or head.
type RegionKinds struct {
	Body []string `json:"body"`
	Head []string `json:"head"`
}

// NewDefaultConfig returns the default recognition configuration. Each model is named by the id under
// which the manifest declares it.
func NewDefaultConfig() Config {
	return Config{
		Runtime:        "",
		Dir:            "",
		ShouldDownload: true,
		Layout: LayoutModel{
			Name: layoutDefault, Path: "", Labels: nil, Minimum: 0, Overlap: 0, Margin: 0,
		},
		Detect: DetectModel{
			Name: detectDefault, Path: "", MaxSide: 0, Expand: 0, Minimum: 0,
		},
		Recognize: RecognizerModel{
			Name: recogDefault, Path: "", Dict: "", Classes: 0, DPI: 300, Height: 0, Jobs: 0, Threads: 0,
		},
		Regions:        RegionKinds{Body: nil, Head: nil},
		Compute:        Compute{Threads: 0, Jobs: 0, Provider: "", ThreadLimit: 0},
		ReportProgress: nil,
	}
}

func (l LayoutModel) GetMinimum() float32 {
	if l.Minimum <= 0 {
		return 0.4
	}
	return l.Minimum
}

func (l LayoutModel) GetOverlap() float64 {
	if l.Overlap <= 0 {
		return 0.6
	}
	return l.Overlap
}

func (l LayoutModel) GetMargin() int {
	if l.Margin <= 0 {
		return 10
	}
	return l.Margin
}

func (l LayoutModel) GetLabels() []string {
	if len(l.Labels) > 0 {
		return l.Labels
	}
	return []string{
		"abstract", "algorithm", "aside_text", "chart", "content",
		"display_formula", LabelDocTitle, "figure_title", "footer",
		"footer_image", "footnote", "formula_number", "header",
		"header_image", "image", "inline_formula", "number",
		LabelParagraphTitle, "reference", "reference_content", "seal",
		"table", LabelText, "vertical_text", "vision_footnote",
	}
}

func (d DetectModel) GetMaxSide() int {
	if d.MaxSide <= 0 {
		return 1600
	}
	return d.MaxSide
}

func (d DetectModel) GetExpansion() int {
	if d.Expand <= 0 {
		return 18
	}
	return d.Expand
}

func (d DetectModel) GetMinimum() float32 {
	if d.Minimum <= 0 {
		return 0.3
	}
	return d.Minimum
}

func (r RecognizerModel) GetDPI() int {
	if r.DPI <= 0 {
		return 300
	}
	return r.DPI
}

func (r RecognizerModel) GetHeight() int {
	if r.Height <= 0 {
		return 48
	}
	return r.Height
}

func (r RegionKinds) GetBody() []string {
	if len(r.Body) > 0 {
		return r.Body
	}
	return []string{
		LabelText, LabelParagraphTitle, LabelDocTitle, "abstract", "content",
		"reference", "reference_content", "footnote", "figure_title",
	}
}

func (r RegionKinds) GetHead() []string {
	if len(r.Head) > 0 {
		return r.Head
	}
	return []string{LabelDocTitle, LabelParagraphTitle}
}

// Compute configures thread counts and session concurrency.
type Compute struct {
	Provider    string
	ThreadLimit int
	Threads     int
	Jobs        int
}

const (
	FallbackThreads = 4
	FallbackJobs    = 4
)

// GetJobs returns the number of lines the recognizer reads at once.
func (c Config) GetJobs() int {
	switch {
	case c.Recognize.Jobs > 0:
		return c.Recognize.Jobs
	case c.Compute.Jobs > 0:
		return c.Compute.Jobs
	}
	return FallbackJobs
}

// GetThreads returns the thread count of the recognizer; cores bounds the fallback.
func (c Config) GetThreads(cores int) int {
	switch {
	case c.Recognize.Threads > 0:
		return c.Recognize.Threads
	case c.Compute.Threads > 0:
		return c.Compute.Threads
	}
	return min(FallbackThreads, cores)
}

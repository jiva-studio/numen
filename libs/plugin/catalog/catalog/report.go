package catalog

// CheckStatus is the result of one check the registry runs on a plugin.
type CheckStatus string

// The results of a check. CheckStatusInfo states a fact and passes nothing; CheckStatusSkipped is a
// check that was not run.
const (
	CheckStatusPass    CheckStatus = "pass"
	CheckStatusWarn    CheckStatus = "warn"
	CheckStatusFail    CheckStatus = "fail"
	CheckStatusInfo    CheckStatus = "info"
	CheckStatusSkipped CheckStatus = "skipped"
)

// Report is what the public registry publishes about a plugin besides its security: the releases of
// every version, newest first, and, of the version it lists, the checks it ran, the quality it
// measured, the third-party code and its known vulnerabilities, the files the plugin downloads and
// the files of its release. Quality and Dependencies are nil where the registry measured or read none.
type Report struct {
	Releases     []Release
	Checks       []Check
	Quality      *Quality
	Dependencies *Dependencies
	Downloads    []Download
	Artifacts    []Artifact
}

// Release is one version of a plugin: the day it was released, in RFC 3339 as the registry gives it,
// its changes one per line, and its notes in Markdown where the author wrote them instead.
type Release struct {
	Version string
	Date    string
	Changes []string
	Notes   string
}

// Check is one check the registry ran on a plugin and what it found, in lines of text.
type Check struct {
	ID     string
	Status CheckStatus
	Detail string
}

// QualityKind is the language a quality measure is of; QualityKindAll measures the plugin as a whole.
type QualityKind string

// The languages of a quality measure.
const (
	QualityKindAll        QualityKind = ""
	QualityKindGo         QualityKind = "go"
	QualityKindTypeScript QualityKind = "ts"
)

// Quality is what the tests of a plugin measure: the mutation score and the coverage of each
// language, the number of its tests and stories, and whether the author reports them.
type Quality struct {
	IsReportedByAuthor bool
	Targets            []QualityTarget
	GoTests            int
	TypeScriptTests    int
	Stories            int
}

// QualityTarget is the mutation score and the coverage of one language of a plugin, in percent; a
// measure that was not taken is nil.
type QualityTarget struct {
	Kind          QualityKind
	MutationScore *float64
	Coverage      *float64
}

// Dependencies is the third-party code of a plugin: its direct packages, the number of indirect Go
// modules and npm packages, and the known vulnerabilities of them.
type Dependencies struct {
	Packages        []Dependency
	IndirectGo      int
	IndirectNPM     int
	Vulnerabilities []Vulnerability
}

// Dependency is one direct third-party package; Ecosystem is go or npm and License is empty where
// it is not known.
type Dependency struct {
	Ecosystem string
	Name      string
	Version   string
	License   string
}

// Vulnerability is one known vulnerability of a third-party package of a plugin and its advisory.
type Vulnerability struct {
	ID        string
	URL       string
	Summary   string
	Ecosystem string
	Name      string
	Version   string
}

// Download is a file a plugin downloads when it runs, such as a runtime, with its file of each platform.
type Download struct {
	ID        string
	Kind      string
	Version   string
	Platforms []DownloadFile
}

// DownloadFile is the file of a download for one platform; Size is nil where it is not known.
type DownloadFile struct {
	Platform string
	Size     *int64
	SHA256   string
}

// Artifact is one file of the release of a plugin; Arch and SHA256 are empty where the registry names none.
type Artifact struct {
	Name     string
	Platform string
	Arch     string
	Size     int64
	SHA256   string
	URL      string
}

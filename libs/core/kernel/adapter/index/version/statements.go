package version

import _ "embed"

// The statements the package reads through a pool of the index database,
// embedded when the package is built.

//go:embed sql/list_content.sql
var listContentSQL string

//go:embed sql/list_note.sql
var listNoteSQL string

//go:embed sql/list.sql
var listSQL string

//go:embed sql/list_under.sql
var listUnderSQL string

//go:embed sql/has_size.sql
var hasSizeSQL string

//go:embed sql/list_content_paths.sql
var listContentPathsSQL string

//go:embed sql/list_property_paths.sql
var listPropertyPathsSQL string

package historylog

import _ "embed"

//go:embed sql/add.sql
var addSQL string

//go:embed sql/last_of_file.sql
var lastOfFileSQL string

//go:embed sql/merge.sql
var mergeSQL string

//go:embed sql/list_of_file.sql
var listOfFileSQL string

//go:embed sql/list_of_change_set.sql
var listOfChangeSetSQL string

//go:embed sql/list_reverts.sql
var listRevertsSQL string

//go:embed sql/list_hashes.sql
var listHashesSQL string

//go:embed sql/list_changes.sql
var listChangesSQL string

//go:embed sql/find_entry.sql
var findEntrySQL string

//go:embed sql/has_change_after.sql
var hasChangeAfterSQL string

//go:embed sql/remove_before.sql
var removeBeforeSQL string

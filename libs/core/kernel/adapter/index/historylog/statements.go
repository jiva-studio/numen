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

//go:embed sql/last_time_of_current_file.sql
var lastTimeOfCurrentFileSQL string

//go:embed sql/list_unwritten.sql
var listUnwrittenSQL string

//go:embed sql/claim.sql
var claimSQL string

//go:embed sql/release.sql
var releaseSQL string

//go:embed sql/confirm.sql
var confirmSQL string

//go:embed sql/has_entry.sql
var hasEntrySQL string

//go:embed sql/add_shared.sql
var addSharedSQL string

//go:embed sql/list_files.sql
var listFilesSQL string

//go:embed sql/save_file.sql
var saveFileSQL string

//go:embed sql/close_files.sql
var closeFilesSQL string

//go:embed sql/forget_file.sql
var forgetFileSQL string

//go:embed sql/forget_files.sql
var forgetFilesSQL string

//go:embed sql/remove_of_file.sql
var removeOfFileSQL string

//go:embed sql/remove_of_vault.sql
var removeOfVaultSQL string

//go:embed sql/list_vault_hashes.sql
var listVaultHashesSQL string

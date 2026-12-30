package absent

import _ "embed"

//go:embed sql/put.sql
var putSQL string

//go:embed sql/list.sql
var listSQL string

//go:embed sql/get.sql
var getSQL string

//go:embed sql/remove.sql
var removeSQL string

//go:embed sql/put_complete_time.sql
var putCompleteTimeSQL string

//go:embed sql/list_complete_times.sql
var listCompleteTimesSQL string

//go:embed sql/put_file_list.sql
var putFileListSQL string

//go:embed sql/remove_provider.sql
var removeProviderSQL string

//go:embed sql/remove_file_list.sql
var removeFileListSQL string

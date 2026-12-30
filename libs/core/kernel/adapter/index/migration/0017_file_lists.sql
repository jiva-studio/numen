-- When each provider last had every file of a vault on this device or in absent_files. Derived data: a plugin states it again
-- after a rebuild. complete_time is nanoseconds since the epoch.
CREATE TABLE file_lists (
    vault_id      TEXT    NOT NULL,
    provider      TEXT    NOT NULL,
    complete_time INTEGER NOT NULL,
    PRIMARY KEY (vault_id, provider)
) WITHOUT ROWID;

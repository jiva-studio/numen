-- The files of the history, the copy of its entries that travels between devices. file of an entry is the file it is
-- in, empty while it is in none, '-' for an entry that is written to no file, and
-- '?' before the name while it is being written. A row of history_file is what this
-- device knows of one file of a vault: modified and last_time are nanoseconds since the epoch, last_time the time of
-- the latest entry and 0 for a file that was not read, is_current set on the file the device adds to.
ALTER TABLE history ADD COLUMN file TEXT NOT NULL DEFAULT '';

CREATE INDEX history_by_file ON history (vault_id, file);

CREATE TABLE history_file (
    vault_id   TEXT    NOT NULL,
    name       TEXT    NOT NULL,
    size       INTEGER NOT NULL,
    modified   INTEGER NOT NULL,
    last_time  INTEGER NOT NULL,
    is_current INTEGER NOT NULL,
    PRIMARY KEY (vault_id, name)
);

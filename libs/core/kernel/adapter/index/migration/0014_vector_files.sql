-- The files of vectors, the copy of the vectors that travels between devices. A row of vector_file is what this
-- device knows of one file of a vault: modified is nanoseconds since the epoch, is_own set on a file this device
-- wrote and is_current on the one it adds the vectors of its recipe to. vector_file_entry holds the hashes of the
-- texts whose vectors the file holds.
CREATE TABLE vector_file (
    vault_id   TEXT    NOT NULL,
    name       TEXT    NOT NULL,
    recipe     TEXT    NOT NULL,
    size       INTEGER NOT NULL,
    modified   INTEGER NOT NULL,
    is_own     INTEGER NOT NULL,
    is_current INTEGER NOT NULL,
    PRIMARY KEY (vault_id, name)
);

CREATE TABLE vector_file_entry (
    vault_id TEXT NOT NULL,
    name     TEXT NOT NULL,
    hash     BLOB NOT NULL,
    PRIMARY KEY (vault_id, name, hash)
) WITHOUT ROWID;

CREATE INDEX vector_file_entry_by_hash ON vector_file_entry (vault_id, hash);

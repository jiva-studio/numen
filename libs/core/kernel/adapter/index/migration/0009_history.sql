-- The writes through the core to the files of each vault. A row names the vault by its identity and not by a
-- reference to vaults: a vault taken off the list keeps its history. A hash is the SHA-256 of a content kept in
-- the content files beside the index, empty where there was no file. time is nanoseconds since the epoch.
CREATE TABLE history (
    id          INTEGER PRIMARY KEY,
    vault_id    TEXT    NOT NULL,
    kind        TEXT    NOT NULL,
    path        TEXT    NOT NULL,
    path_before TEXT    NOT NULL,
    hash_before TEXT    NOT NULL,
    hash_after  TEXT    NOT NULL,
    caller      TEXT    NOT NULL,
    run         TEXT    NOT NULL,
    time        INTEGER NOT NULL
);

CREATE INDEX history_by_path ON history (vault_id, path);

CREATE INDEX history_by_run ON history (vault_id, run);

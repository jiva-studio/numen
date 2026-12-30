-- An entry of the history is unique within its vault: two vaults of the index can read the same files of the history.
DROP INDEX history_by_ulid;

CREATE UNIQUE INDEX history_by_ulid ON history (vault_id, ulid);

-- An entry that another vault held was not added when its file was read, so every file that was read is read again: no
-- file was modified before the epoch. A file with last_time 0 gave no entry, and its age is its modified time.
UPDATE history_file SET modified = -1 WHERE last_time <> 0;

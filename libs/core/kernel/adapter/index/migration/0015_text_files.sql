-- The text versions of the files of the vaults, one row for each file of a text. A row is made from the first line of
-- the file, and path is the file of the vault it is filed at, empty while no file has its root. The root is the size and the hash
-- of the content of a file, or a property of a note. file_modified is nanoseconds since the epoch.
--
-- The texts recorded before are in no such file, so none of them stays. A source that had one gets an event, so its
-- plugin makes the text again.
INSERT INTO file_changes (vault_id, source_id, event, seq, change_time, path)
SELECT s.vault_id, s.id, 'file.changed',
       f.last_seq + row_number() OVER (PARTITION BY s.vault_id ORDER BY s.id),
       CAST(unixepoch('subsec') * 1000000000 AS INTEGER), s.path
FROM sources s
JOIN vaults v ON v.id = s.vault_id
JOIN change_feeds f ON f.vault_id = s.vault_id
WHERE s.kind = 'file'
  AND EXISTS (
      SELECT 1 FROM text_versions t
      WHERE t.vault = v.identifier AND t.path = s.path AND t.source_version_id = '' AND t.source_property_key = ''
  )
ON CONFLICT (vault_id, source_id, event) DO UPDATE SET
    seq         = excluded.seq,
    change_time = excluded.change_time,
    path        = excluded.path;

UPDATE change_feeds AS f
SET last_seq = max(f.last_seq, coalesce((SELECT max(c.seq) FROM file_changes c WHERE c.vault_id = f.vault_id), 0));

DROP TABLE text_versions;

CREATE TABLE text_versions (
    id                  INTEGER PRIMARY KEY,
    vault               TEXT    NOT NULL,
    file                TEXT    NOT NULL,
    file_size           INTEGER NOT NULL,
    file_modified       INTEGER NOT NULL,
    path                TEXT    NOT NULL,
    plugin_id           TEXT    NOT NULL,
    key                 TEXT    NOT NULL,
    source_version_id   TEXT    NOT NULL,
    kind                TEXT    NOT NULL,
    input_hash          TEXT    NOT NULL,
    text_hash           TEXT    NOT NULL,
    root_size           INTEGER NOT NULL,
    root_hash           TEXT    NOT NULL,
    root_property_key   TEXT    NOT NULL,
    root_property_value TEXT    NOT NULL,
    is_partial          INTEGER NOT NULL,
    create_time         INTEGER NOT NULL,
    write_time          INTEGER NOT NULL,
    UNIQUE (vault, file)
);

CREATE INDEX text_versions_by_path ON text_versions (vault, path);

CREATE INDEX text_versions_by_content ON text_versions (vault, root_hash);

CREATE INDEX text_versions_by_size ON text_versions (vault, root_size);

CREATE INDEX text_versions_by_property ON text_versions (vault, root_property_key, root_property_value);

CREATE INDEX sources_by_size ON sources (vault_id, size);

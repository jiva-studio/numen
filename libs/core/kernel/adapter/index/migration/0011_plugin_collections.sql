-- Version 10 belongs to an earlier, incompatible schema.
CREATE TABLE plugin_collections (
    vault_id INTEGER NOT NULL REFERENCES vaults(id) ON DELETE CASCADE,
    plugin_id TEXT NOT NULL,
    collection_id TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0),
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    PRIMARY KEY (vault_id, plugin_id, collection_id)
);

CREATE TABLE plugin_sources (
    id INTEGER PRIMARY KEY,
    vault_id INTEGER NOT NULL,
    plugin_id TEXT NOT NULL,
    collection_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    generation INTEGER NOT NULL,
    kind TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK (revision > 0),
    digest TEXT NOT NULL,
    UNIQUE (vault_id, plugin_id, collection_id, source_id),
    FOREIGN KEY (vault_id, plugin_id, collection_id)
        REFERENCES plugin_collections (vault_id, plugin_id, collection_id) ON DELETE CASCADE
);

CREATE TABLE plugin_passages (
    id INTEGER PRIMARY KEY,
    source_row INTEGER NOT NULL REFERENCES plugin_sources(id) ON DELETE CASCADE,
    selector TEXT NOT NULL,
    start INTEGER NOT NULL CHECK (start >= 0),
    length INTEGER NOT NULL CHECK (length > 0),
    hash TEXT NOT NULL,
    author TEXT NOT NULL,
    written_at INTEGER NOT NULL,
    group_id TEXT NOT NULL,
    ordinal INTEGER NOT NULL CHECK (ordinal >= -1),
    UNIQUE (source_row, selector, start, length)
);

CREATE INDEX plugin_passages_by_hash ON plugin_passages(hash);
CREATE INDEX plugin_passages_by_group ON plugin_passages(source_row, group_id, ordinal);

CREATE VIRTUAL TABLE plugin_passages_fts USING fts5 (
    text,
    content='',
    contentless_delete=1,
    prefix='2 3'
);

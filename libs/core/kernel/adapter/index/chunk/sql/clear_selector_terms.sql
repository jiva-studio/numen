DELETE FROM plugin_passages_fts WHERE rowid IN (
    SELECT id FROM plugin_passages WHERE source_row = ?1 AND selector IN (SELECT value FROM json_each(?2))
);

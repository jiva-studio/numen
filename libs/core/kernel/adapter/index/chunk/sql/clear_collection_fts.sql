DELETE FROM plugin_passages_fts WHERE rowid IN (SELECT id FROM plugin_passages WHERE source_row = ?);

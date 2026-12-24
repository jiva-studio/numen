DELETE FROM plugin_passages WHERE source_row = ?1 AND selector IN (SELECT value FROM json_each(?2));

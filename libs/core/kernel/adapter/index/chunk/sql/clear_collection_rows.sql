DELETE FROM plugin_passages
WHERE source_row IN (
    SELECT id FROM plugin_sources WHERE vault_id = ?1 AND plugin_id = ?2 AND collection_id = ?3
);

SELECT DISTINCT p.hash
FROM plugin_passages p
JOIN plugin_sources s ON s.id = p.source_row
WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3;

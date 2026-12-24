SELECT collection_id, generation
FROM plugin_collections
WHERE vault_id = ?1 AND plugin_id = ?2
ORDER BY collection_id;

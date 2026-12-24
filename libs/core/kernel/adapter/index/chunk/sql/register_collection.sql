INSERT INTO plugin_collections (vault_id, plugin_id, collection_id, generation, enabled)
VALUES (?1, ?2, ?3, 1, ?4)
ON CONFLICT(vault_id, plugin_id, collection_id) DO UPDATE SET enabled = plugin_collections.enabled
RETURNING generation, enabled;

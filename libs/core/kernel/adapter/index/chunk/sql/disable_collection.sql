UPDATE plugin_collections
SET generation = generation + 1, enabled = 0
WHERE vault_id = ?1 AND plugin_id = ?2 AND collection_id = ?3 AND generation = ?4
RETURNING generation;

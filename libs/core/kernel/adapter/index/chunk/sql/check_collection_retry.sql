SELECT EXISTS (
    SELECT 1
    FROM plugin_sources s
    JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
    WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
      AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
      AND s.source_id = ?5 AND s.revision = ?6 AND s.digest = ?7
);

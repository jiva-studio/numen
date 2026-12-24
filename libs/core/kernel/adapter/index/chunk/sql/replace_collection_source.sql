-- Only a live generation can advance a source. Its row survives removal.
INSERT INTO plugin_sources (vault_id, plugin_id, collection_id, generation, source_id, kind, revision, digest)
SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8
FROM plugin_collections
WHERE vault_id = ?1 AND plugin_id = ?2 AND collection_id = ?3 AND generation = ?4 AND enabled = 1
  AND (?9 = 0 OR EXISTS (
      SELECT 1 FROM plugin_sources s WHERE s.vault_id = ?1 AND s.plugin_id = ?2
        AND s.collection_id = ?3 AND s.generation = ?4 AND s.source_id = ?5
        AND s.kind = ?6 AND s.revision = ?9
  ))
ON CONFLICT(vault_id, plugin_id, collection_id, source_id) DO UPDATE SET
    generation = excluded.generation,
    kind = excluded.kind,
    revision = excluded.revision,
    digest = excluded.digest
WHERE excluded.generation > plugin_sources.generation
   OR (excluded.generation = plugin_sources.generation AND excluded.revision > plugin_sources.revision)
RETURNING id;

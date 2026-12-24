SELECT p.hash
FROM plugin_passages p
JOIN plugin_sources s ON s.id = p.source_row
JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
JOIN coarse_recipe r ON r.id = 1 AND r.recipe = ?14
JOIN vector_recipes m ON m.recipe = r.recipe AND m.width = ?15
WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
  AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
  AND s.source_id = ?5 AND s.revision = ?6
  AND p.id = ?7 AND p.selector = ?8 AND p.start = ?9 AND p.length = ?10
  AND p.hash = ?11 AND p.author = ?12 AND p.written_at = ?13;

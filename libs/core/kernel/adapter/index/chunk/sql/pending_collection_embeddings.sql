SELECT p.id, s.source_id, s.revision, p.selector, p.start, p.length, p.hash,
       p.author, p.written_at, m.width
FROM plugin_passages p
JOIN plugin_sources s ON s.id = p.source_row
JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
JOIN coarse_recipe r ON r.id = 1 AND r.recipe = ?5
JOIN vector_recipes m ON m.recipe = r.recipe
WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
  AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
  AND NOT EXISTS (SELECT 1 FROM vectors v WHERE v.hash = unhex(p.hash) AND v.recipe = r.recipe)
ORDER BY p.id
LIMIT ?6;

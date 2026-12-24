-- Exact candidates from a single authorized scope. The ranker applies both caps.
SELECT p.id, s.source_id, s.revision, p.selector, p.start, p.length, p.hash,
       p.author, p.written_at, v.embedding
FROM plugin_passages p
JOIN plugin_sources s ON s.id = p.source_row
JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
JOIN vectors v ON v.hash = unhex(p.hash) AND v.recipe = ?7
JOIN coarse_recipe r ON r.id = 1 AND r.recipe = v.recipe
JOIN vector_recipes m ON m.recipe = r.recipe AND m.width = ?8
WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
  AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
  AND s.kind = ?5 AND s.source_id <> ?6
  AND (?9 = '' OR (
      s.source_id = ?9 AND p.group_id <> '' AND p.ordinal >= 0
      AND p.ordinal < (
          SELECT min(anchor.ordinal) FROM plugin_passages anchor
          WHERE anchor.source_row = s.id AND anchor.group_id = ?10 AND anchor.ordinal >= 0
          HAVING min(anchor.ordinal) = max(anchor.ordinal)
      )
  ));

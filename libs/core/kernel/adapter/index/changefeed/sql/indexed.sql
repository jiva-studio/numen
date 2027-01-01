-- Only small chunks long enough for this model require a vector.
SELECT NOT EXISTS (
    SELECT 1 FROM chunks c
    LEFT JOIN vectors v ON v.hash = unhex(c.hash) AND v.recipe = ?3
    WHERE c.vault_id = ?1 AND c.source_id = ?2
      AND c.parent_id IS NOT NULL AND c.length >= ?4
      AND (v.hash IS NULL OR NOT EXISTS (SELECT 1 FROM chunks_vec WHERE chunk_id = c.id))
);

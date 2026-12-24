DELETE FROM vectors
WHERE hash IN (
    SELECT unhex(p.hash) FROM plugin_passages p JOIN plugin_sources s ON s.id = p.source_row
    WHERE s.vault_id = ?1
)
AND NOT EXISTS (SELECT 1 FROM chunks WHERE unhex(chunks.hash) = vectors.hash)
AND NOT EXISTS (
    SELECT 1 FROM plugin_passages p JOIN plugin_sources s ON s.id = p.source_row
    WHERE s.vault_id <> ?1 AND unhex(p.hash) = vectors.hash
);

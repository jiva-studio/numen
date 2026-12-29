-- The vectors of the recipe for texts of the vault that are in no file of the vault.
SELECT DISTINCT v.hash, v.embedding
FROM vaults t
JOIN chunks c ON c.vault_id = t.id
JOIN vectors v ON v.hash = unhex(c.hash) AND v.recipe = ?1
WHERE t.identifier = ?2 AND c.parent_id IS NOT NULL AND length(v.hash) = 32 AND length(v.embedding) = ?3
  AND NOT EXISTS (
      SELECT 1 FROM vector_file_entry e
      JOIN vector_file f ON f.vault_id = e.vault_id AND f.name = e.name
      WHERE e.vault_id = ?2 AND e.hash = v.hash AND f.recipe = ?1)
ORDER BY v.hash
LIMIT ?4;

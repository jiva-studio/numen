-- The next pass over the vault reads the files that have the root again. A note needs no mark: the pass compares its text
-- with the version it was cut from.
-- Arguments: vault, size, hash.
UPDATE sources
SET recipe = NULL
WHERE kind = 'file' AND size = ?2 AND coalesce(content_hash, ?3) = ?3
  AND vault_id = (SELECT id FROM vaults WHERE identifier = ?1);

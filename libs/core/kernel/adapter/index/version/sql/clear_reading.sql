-- The file is read again by the next pass over the vault.
UPDATE sources
SET recipe = NULL
WHERE kind = 'file' AND path = ?2
  AND vault_id = (SELECT id FROM vaults WHERE identifier = ?1);

-- The hashes of a file that a chunk of the vault still has.
SELECT e.hash
FROM vector_file_entry e
WHERE e.vault_id = ?1 AND e.name = ?2 AND EXISTS (
    SELECT 1 FROM chunks c JOIN vaults t ON t.id = c.vault_id
    WHERE c.hash = lower(hex(e.hash)) AND t.identifier = ?1 AND c.parent_id IS NOT NULL);

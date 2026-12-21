-- Whether an entry of the vault after the id wrote the path, or moved or removed a file from it.
SELECT EXISTS (
    SELECT 1 FROM history WHERE vault_id = ?1 AND id > ?2 AND (path = ?3 OR path_before = ?3)
);

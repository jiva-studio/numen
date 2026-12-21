-- Whether an entry of the vault after the id wrote the path, or moved or removed the file or a folder above it from
-- where it was.
SELECT EXISTS (
    SELECT 1 FROM history
    WHERE vault_id = ?1 AND id > ?2 AND (
        path = ?3 OR path_before = ?3
        OR (path_before <> '' AND substr(?3, 1, length(path_before) + 1) = path_before || '/')
    )
);

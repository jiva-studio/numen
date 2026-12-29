-- Whether an entry of the vault after the time ?2 and the row ?4 wrote the path, or moved or removed the file or a folder above it from
-- where it was.
SELECT EXISTS (
    SELECT 1 FROM history
    WHERE vault_id = ?1 AND (time, id) > (?2, ?4) AND (
        path = ?3 OR path_before = ?3
        OR (path_before <> '' AND substr(?3, 1, length(path_before) + 1) = path_before || '/')
    )
);

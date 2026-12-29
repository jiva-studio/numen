-- The files of the vault that have the content, held or listed. A file of the size whose hash is not known is one of
-- them: it can have the content.
-- Arguments: vault, size, hash.
SELECT s.path
FROM vaults v
JOIN sources s ON s.vault_id = v.id AND s.size = ?2
WHERE v.identifier = ?1 AND s.kind <> 'plugin' AND coalesce(s.content_hash, ?3) = ?3
UNION
SELECT path FROM absent_files WHERE vault_id = ?1 AND size = ?2 AND lower(hash) = ?3
ORDER BY 1;

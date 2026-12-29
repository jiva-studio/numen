-- The files of the vault that have one of the roots, held or listed. A file of the size of a root whose hash is not known
-- is one of them: it can have the content.
-- Arguments: vault, the roots as a JSON array of objects with size, hash, key and value.
WITH roots AS MATERIALIZED (
    SELECT value ->> 'size' AS size, value ->> 'hash' AS hash, value ->> 'key' AS key, value ->> 'value' AS value
    FROM json_each(?2)
)
SELECT s.path
FROM roots r
CROSS JOIN vaults v
JOIN sources s ON s.vault_id = v.id AND s.size = r.size
WHERE v.identifier = ?1 AND r.key = '' AND s.kind <> 'plugin' AND coalesce(s.content_hash, r.hash) = r.hash
UNION
SELECT a.path
FROM roots r
CROSS JOIN absent_files a
WHERE a.vault_id = ?1 AND r.key = '' AND a.size = r.size AND lower(a.hash) = r.hash
UNION
SELECT s.path
FROM vaults v
JOIN notes n ON n.vault_id = v.id
JOIN sources s ON s.id = n.source_id
JOIN json_each(n.frontmatter) p
WHERE v.identifier = ?1
  AND EXISTS (SELECT 1 FROM roots WHERE key <> '')
  AND (p.key, p.atom) IN (SELECT key, value FROM roots WHERE key <> '')
ORDER BY 1;

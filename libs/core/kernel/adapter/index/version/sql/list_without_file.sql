-- The versions whose root no file of the vault has, held or listed. A file of the size of a root whose hash is not known
-- can have it.
-- Arguments: vault.
WITH properties AS MATERIALIZED (
    SELECT p.key AS key, p.atom AS value
    FROM vaults v
    JOIN notes n ON n.vault_id = v.id
    JOIN json_each(n.frontmatter) p
    WHERE v.identifier = ?1 AND p.atom IS NOT NULL
      AND EXISTS (SELECT 1 FROM text_versions WHERE vault = ?1 AND root_property_key <> '')
      AND p.key IN (SELECT root_property_key FROM text_versions WHERE vault = ?1 AND root_property_key <> '')
)
SELECT t.file, t.file_size, t.file_modified, t.path, t.plugin_id, t.key, t.source_version_id, t.kind, t.input_hash, t.text_hash,
       t.root_size, t.root_hash, t.root_property_key, t.root_property_value, t.is_partial, t.create_time, t.write_time, t.lost_time
FROM text_versions t
WHERE t.vault = ?1 AND CASE
    WHEN t.root_property_key <> '' THEN (t.root_property_key, t.root_property_value) NOT IN (SELECT key, value FROM properties)
    ELSE NOT EXISTS (
        SELECT 1
        FROM vaults v
        JOIN sources s ON s.vault_id = v.id AND s.size = t.root_size
        WHERE v.identifier = ?1 AND s.kind <> 'plugin' AND coalesce(s.content_hash, t.root_hash) = t.root_hash
    ) AND NOT EXISTS (
        SELECT 1 FROM absent_files a WHERE a.vault_id = ?1 AND a.size = t.root_size AND lower(a.hash) = t.root_hash
    )
END
ORDER BY t.create_time, t.id;

-- The versions made from a property the note at the path has, and those made from a property that are filed at it.
SELECT file, file_size, file_modified, path, plugin_id, key, source_version_id, kind, input_hash, text_hash,
       root_size, root_hash, root_property_key, root_property_value, is_partial, create_time, write_time, lost_time
FROM text_versions
WHERE vault = ?1 AND root_property_key <> '' AND id IN (
    SELECT t.id
    FROM vaults v
    JOIN sources s ON s.vault_id = v.id AND s.path = ?2
    JOIN notes n ON n.source_id = s.id
    JOIN json_each(n.frontmatter) p
    JOIN text_versions t ON t.vault = ?1 AND t.root_property_key = p.key AND t.root_property_value = p.atom
    WHERE v.identifier = ?1
    UNION
    SELECT id FROM text_versions WHERE vault = ?1 AND path = ?2
)
ORDER BY create_time, id;

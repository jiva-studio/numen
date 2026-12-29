-- The versions filed at a path, or at everything under it.
-- Arguments: vault, the path, the range under the path.
SELECT file, file_size, file_modified, path, plugin_id, key, source_version_id, kind, input_hash, text_hash,
       root_size, root_hash, root_property_key, root_property_value, is_partial, create_time, write_time, lost_time
FROM text_versions
WHERE vault = ? AND (path = ? OR (path >= ? AND path < ?))
ORDER BY create_time, id;

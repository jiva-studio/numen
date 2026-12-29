-- A file read again keeps the path it is filed at when the caller names none.
INSERT INTO text_versions
    (vault, file, file_size, file_modified, path, plugin_id, key, source_version_id, kind, input_hash, text_hash,
     root_size, root_hash, root_property_key, root_property_value, is_partial, create_time, write_time)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (vault, file) DO UPDATE SET
    file_size           = excluded.file_size,
    file_modified       = excluded.file_modified,
    path                = CASE WHEN excluded.path = '' THEN text_versions.path ELSE excluded.path END,
    lost_time           = CASE WHEN excluded.path = '' THEN text_versions.lost_time ELSE 0 END,
    plugin_id           = excluded.plugin_id,
    key                 = excluded.key,
    source_version_id   = excluded.source_version_id,
    kind                = excluded.kind,
    input_hash          = excluded.input_hash,
    text_hash           = excluded.text_hash,
    root_size           = excluded.root_size,
    root_hash           = excluded.root_hash,
    root_property_key   = excluded.root_property_key,
    root_property_value = excluded.root_property_value,
    is_partial          = excluded.is_partial,
    create_time         = excluded.create_time,
    write_time          = excluded.write_time;

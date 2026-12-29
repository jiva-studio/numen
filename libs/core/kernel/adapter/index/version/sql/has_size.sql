SELECT EXISTS (SELECT 1 FROM text_versions WHERE vault = ? AND root_size = ? AND root_hash <> '');

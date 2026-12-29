SELECT name, size, modified, last_time, is_current FROM history_file WHERE vault_id = ? ORDER BY name;

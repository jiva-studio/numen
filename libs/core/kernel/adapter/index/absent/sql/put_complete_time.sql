INSERT INTO file_lists (vault_id, provider, complete_time) VALUES (?, ?, ?)
ON CONFLICT DO UPDATE SET complete_time = excluded.complete_time;

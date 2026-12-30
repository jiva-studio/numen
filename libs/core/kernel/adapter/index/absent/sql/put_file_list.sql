-- 0 is a list that was never complete.
INSERT INTO file_lists (vault_id, provider, complete_time) VALUES (?, ?, 0)
ON CONFLICT DO NOTHING;

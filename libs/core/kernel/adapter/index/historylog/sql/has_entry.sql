SELECT EXISTS (SELECT 1 FROM history WHERE vault_id = ? AND ulid = ?);

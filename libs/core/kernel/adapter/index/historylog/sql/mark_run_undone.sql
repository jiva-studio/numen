UPDATE history SET is_run_undone = 1 WHERE vault_id = ? AND run = ? AND id <= ?;

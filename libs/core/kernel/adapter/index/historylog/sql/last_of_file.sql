SELECT id, kind, path, path_before, hash_before, hash_after, caller, run, time, is_run_undone FROM history
WHERE vault_id = ? AND path = ? ORDER BY id DESC LIMIT 1;

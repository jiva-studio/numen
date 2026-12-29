SELECT id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set FROM history
WHERE vault_id = ? AND change_set = ? ORDER BY time, id;

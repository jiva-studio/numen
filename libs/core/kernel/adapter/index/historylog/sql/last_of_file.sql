SELECT id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set FROM history
WHERE vault_id = ? AND path = ? ORDER BY time DESC, id DESC LIMIT 1;

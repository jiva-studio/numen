INSERT OR IGNORE INTO history (vault_id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set, ulid, file)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

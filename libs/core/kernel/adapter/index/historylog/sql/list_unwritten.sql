SELECT id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set, ulid FROM history
WHERE vault_id = ? AND (file = '' OR file GLOB '[?]*') AND time <= ? ORDER BY time, id;

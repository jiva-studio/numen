SELECT id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set,
    EXISTS (
        SELECT 1 FROM history AS r
        WHERE r.vault_id = h.vault_id AND r.reverts_change_set = h.change_set AND h.change_set <> '' AND r.id > h.id
    ) AS is_reverted
FROM history AS h
WHERE vault_id = ? AND path = ? ORDER BY id DESC LIMIT 1;

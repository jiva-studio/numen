-- The entries of a vault older than the entry ?2 (all when 0), newest first, whose path or path before contains ?3
-- ignoring case, of the source ?4: the person (an undo, or no caller and no change set), an agent (a change set that
-- reverts none), or a plugin outside a change set (the plugin ?5 when it is not empty).
SELECT id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set,
    EXISTS (
        SELECT 1 FROM history AS r
        WHERE r.vault_id = h.vault_id AND r.reverts_change_set = h.change_set AND h.change_set <> '' AND r.id > h.id
    ) AS is_reverted
FROM history AS h
WHERE vault_id = ?1
  AND (?2 = 0 OR id < ?2)
  AND (?3 = '' OR instr(lower(path), lower(?3)) > 0 OR instr(lower(path_before), lower(?3)) > 0)
  AND (?4 = ''
    OR (?4 = 'person' AND caller = '' AND (change_set = '' OR reverts_change_set <> ''))
    OR (?4 = 'agent' AND change_set <> '' AND reverts_change_set = '')
    OR (?4 = 'plugin' AND caller <> '' AND change_set = '' AND (?5 = '' OR caller = ?5)))
ORDER BY id DESC
LIMIT ?6;

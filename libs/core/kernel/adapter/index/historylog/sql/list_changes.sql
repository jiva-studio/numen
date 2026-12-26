-- The entries of a vault older than the entry ?2 (all when 0), newest first, whose path or path before contains ?3
-- ignoring case, of the source ?4: the person (no caller, no run), an agent run, or a plugin outside a run (the
-- plugin ?5 when it is not empty).
SELECT id, kind, path, path_before, hash_before, hash_after, caller, run, time, is_run_undone FROM history
WHERE vault_id = ?1
  AND (?2 = 0 OR id < ?2)
  AND (?3 = '' OR instr(lower(path), lower(?3)) > 0 OR instr(lower(path_before), lower(?3)) > 0)
  AND (?4 = ''
    OR (?4 = 'person' AND caller = '' AND run = '')
    OR (?4 = 'agent' AND run <> '')
    OR (?4 = 'plugin' AND caller <> '' AND run = '' AND (?5 = '' OR caller = ?5)))
ORDER BY id DESC
LIMIT ?6;

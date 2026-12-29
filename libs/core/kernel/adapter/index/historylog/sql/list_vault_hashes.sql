SELECT hash_before FROM history WHERE vault_id = ?1 AND hash_before <> ''
UNION
SELECT hash_after FROM history WHERE vault_id = ?1 AND hash_after <> '';

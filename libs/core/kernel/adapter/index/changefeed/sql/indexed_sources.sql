SELECT s.vault_id, s.id, v.identifier
FROM sources s
JOIN vaults v ON v.id = s.vault_id
WHERE s.kind <> 'plugin'
  AND (s.kind = 'note' OR EXISTS (SELECT 1 FROM chunks c WHERE c.source_id = s.id))
ORDER BY s.vault_id, s.id;

SELECT DISTINCT c.vault_id, c.source_id, v.identifier
FROM json_each(?1) ids
JOIN chunks c ON c.id = ids.value
JOIN sources s ON s.id = c.source_id AND s.vault_id = c.vault_id
JOIN vaults v ON v.id = c.vault_id
WHERE s.kind <> 'plugin'
ORDER BY c.vault_id, c.source_id;

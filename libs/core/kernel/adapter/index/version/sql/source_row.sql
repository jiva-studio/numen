SELECT s.vault_id, s.id
FROM sources s
JOIN vaults v ON v.id = s.vault_id
WHERE v.identifier = ? AND s.path = ? AND s.kind = 'file';

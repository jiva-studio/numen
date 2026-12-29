-- The notes of the vault that have the property.
-- Arguments: vault, key, value.
SELECT s.path
FROM vaults v
JOIN notes n ON n.vault_id = v.id
JOIN sources s ON s.id = n.source_id
JOIN json_each(n.frontmatter) p ON p.key = ?2 AND p.atom = ?3
WHERE v.identifier = ?1
ORDER BY 1;

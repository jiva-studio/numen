SELECT change_set, reverts_change_set, max(id) FROM history
WHERE vault_id = ? AND reverts_change_set <> ''
GROUP BY change_set, reverts_change_set;

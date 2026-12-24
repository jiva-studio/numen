SELECT c.generation FROM plugin_collections c JOIN vaults v ON v.id = c.vault_id
WHERE v.identifier = ?1 AND c.plugin_id = ?2 AND c.collection_id = ?3 AND c.enabled = 1;

SELECT count(*)
FROM json_each(?5) j
JOIN plugin_passages p ON p.id = json_extract(j.value, '$.Row')
JOIN plugin_sources s ON s.id = p.source_row
JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
JOIN vaults v ON v.id = s.vault_id
WHERE v.identifier = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
  AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
  AND s.source_id = json_extract(j.value, '$.SourceID') AND s.revision = json_extract(j.value, '$.Revision')
  AND p.selector = json_extract(j.value, '$.Selector') AND p.start = json_extract(j.value, '$.Start')
  AND p.length = json_extract(j.value, '$.Length') AND p.hash = json_extract(j.value, '$.Hash');

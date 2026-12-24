WITH selected AS (
    SELECT p.id, p.selector, p.start, p.length, p.hash, p.author, p.written_at, p.group_id, p.ordinal
    FROM plugin_passages p
    JOIN plugin_sources s ON s.id = p.source_row
    JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
    WHERE s.vault_id = ?1 AND s.plugin_id = ?2 AND s.collection_id = ?3
      AND c.enabled = 1 AND c.generation = ?4 AND s.generation = ?4
      AND s.source_id = ?5 AND s.kind = ?6 AND s.revision = ?7
)
SELECT (SELECT count(*) FROM selected) = ?9 AND count(DISTINCT p.id) = ?9
FROM selected p JOIN json_each(?8) j
WHERE p.selector = json_extract(j.value, '$[0]') AND p.start = json_extract(j.value, '$[1]')
  AND p.length = json_extract(j.value, '$[2]') AND p.hash = json_extract(j.value, '$[3]')
  AND p.author = json_extract(j.value, '$[4]') AND p.written_at = json_extract(j.value, '$[5]')
  AND p.group_id = json_extract(j.value, '$[6]') AND p.ordinal = json_extract(j.value, '$[7]');

-- The host supplies one authorized collection and its current generation.
WITH hits AS MATERIALIZED (
    SELECT p.id, s.id AS source_row, s.source_id, s.revision, p.selector,
           p.start, p.length, p.hash, p.author, p.written_at,
           -bm25(plugin_passages_fts) AS score
    FROM plugin_passages_fts
    JOIN plugin_passages p ON p.id = plugin_passages_fts.rowid
    JOIN plugin_sources s ON s.id = p.source_row
    JOIN plugin_collections c USING (vault_id, plugin_id, collection_id)
    WHERE plugin_passages_fts MATCH ?1
      AND s.vault_id = ?2 AND s.plugin_id = ?3 AND s.collection_id = ?4
      AND c.enabled = 1 AND c.generation = ?5 AND s.generation = ?5
      AND s.kind = ?6 AND s.source_id <> ?7
      AND (?10 = '' OR (
          s.source_id = ?10 AND p.group_id <> '' AND p.ordinal >= 0
          AND p.ordinal < (
              SELECT min(anchor.ordinal) FROM plugin_passages anchor
              WHERE anchor.source_row = s.id AND anchor.group_id = ?11 AND anchor.ordinal >= 0
              HAVING min(anchor.ordinal) = max(anchor.ordinal)
          )
      ))
), ranked AS (
    SELECT *, row_number() OVER (PARTITION BY source_row ORDER BY score DESC, id) AS position
    FROM hits
)
SELECT id, source_id, revision, selector, start, length, hash, author, written_at, score
FROM ranked
WHERE position <= ?8
ORDER BY score DESC, id
LIMIT ?9;

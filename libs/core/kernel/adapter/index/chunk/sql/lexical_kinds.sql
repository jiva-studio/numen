-- The chunks of one vault whose text matches the words typed, restricted to
-- chosen source kinds, best first. A path prefix limits the sources before the
-- list is truncated to the limit.
WITH hits AS (
    SELECT chunks_fts.rowid, bm25(chunks_fts) AS rank
    FROM chunks_fts
    JOIN chunks c ON c.id = chunks_fts.rowid
    JOIN sources s ON s.id = c.source_id
    WHERE chunks_fts MATCH ?1
      AND c.vault_id = ?2
      AND s.kind IN (SELECT value FROM json_each(?3))
      AND (s.kind <> 'plugin' OR (substr(s.path, 1, length(?7)) = ?7
           AND (?8 = '' OR substr(s.path, 1, length(?8)) <> ?8)))
      AND (substr(s.path, 1, length(?5)) = ?5 OR substr(s.path, 1, length(?6)) = ?6)
    ORDER BY rank
    LIMIT ?4
)
SELECT c.id, s.path, s.kind, COALESCE(s.producer, ''), COALESCE(s.content_hash, ''),
       COALESCE(p.start, c.start),
       COALESCE(p.length, c.length),
       COALESCE(p.location, c.location, ''),
       c.start - COALESCE(p.start, c.start),
       -h.rank
FROM hits h
JOIN chunks c ON c.id = h.rowid
JOIN sources s ON s.id = c.source_id
LEFT JOIN chunks p ON p.id = c.parent_id
ORDER BY h.rank;


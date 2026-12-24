-- The names in one vault that match the words typed: a note's own title first,
-- then the headings inside notes.
--
-- Each is ranked against its own population and the two are never weighed
-- against each other: a note called what was typed answers before a note with a
-- line in it called that, whatever either score says. `is_heading` holds that
-- order.
--
-- `line` is -1 for a title, which is on no line of the prose.
--
-- `marked` is the name with the run that matched wrapped in the two marks bound
-- to the query, which is the index saying where it matched. A word reached by
-- its prefix is marked whole.
--
-- A note contributes at most two headings, settled before the limit is applied,
-- so the notes ranking below a crowded one still reach the person. The index is
-- asked for the score and the marks, and the thinning stands one level out.
SELECT * FROM (
    SELECT 0                                AS is_heading,
           s.path                           AS path,
           COALESCE(n.title, titles_fts.text) AS title,
           COALESCE(n.type, '')             AS type,
           COALESCE(s.content_hash, '')     AS content_hash,
           -1                               AS line,
           highlight(titles_fts, 0, ?, ?)   AS marked,
           bm25(titles_fts)                 AS score
    FROM titles_fts
    JOIN sources s ON s.id = titles_fts.rowid
    LEFT JOIN notes n ON n.source_id = s.id
    WHERE titles_fts MATCH ? AND s.vault_id = ?
      AND ((? AND n.source_id IS NOT NULL) OR (? AND s.kind = 'plugin'
           AND substr(s.path, 1, length(?)) = ?
           AND (? = '' OR substr(s.path, 1, length(?)) <> ?)))
    ORDER BY score
    LIMIT ?
)
UNION ALL
SELECT is_heading, path, title, type, content_hash, line, marked, score FROM (
    SELECT is_heading, path, title, type, content_hash, line, marked, score,
           ROW_NUMBER() OVER (PARTITION BY note_id ORDER BY score) AS row_number
    FROM (
        SELECT 1                                AS is_heading,
               s.path                           AS path,
               n.title                          AS title,
               n.type                           AS type,
               ''                               AS content_hash,
               h.line                           AS line,
               h.note_id                        AS note_id,
               highlight(headings_fts, 0, ?, ?) AS marked,
               bm25(headings_fts)               AS score
        FROM headings_fts
        JOIN headings h ON h.id = headings_fts.rowid
        JOIN notes n ON n.source_id = h.note_id
        JOIN sources s ON s.id = n.source_id
        WHERE headings_fts MATCH ? AND n.vault_id = ? AND ?
    )
)
WHERE row_number <= ?
ORDER BY is_heading, score
LIMIT ?;

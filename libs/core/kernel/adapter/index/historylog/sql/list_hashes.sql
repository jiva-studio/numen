-- Every hash a row references, the one whose last reference is oldest first. Within a row the content before is
-- older than the content after.
SELECT hash FROM (
    SELECT hash_before AS hash, id * 2 AS place FROM history
    UNION ALL
    SELECT hash_after AS hash, id * 2 + 1 AS place FROM history
)
WHERE hash <> ''
GROUP BY hash
ORDER BY max(place);

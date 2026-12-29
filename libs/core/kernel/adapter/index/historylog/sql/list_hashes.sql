-- Every hash a row references, the one whose last reference is oldest first. Within a row the content before is
-- older than the content after.
SELECT hash FROM (
    SELECT hash, time, id, side,
        row_number() OVER (PARTITION BY hash ORDER BY time DESC, id DESC, side DESC) AS place
    FROM (
        SELECT hash_before AS hash, time, id, 0 AS side FROM history
        UNION ALL
        SELECT hash_after AS hash, time, id, 1 AS side FROM history
    )
    WHERE hash <> ''
)
WHERE place = 1
ORDER BY time, id, side;

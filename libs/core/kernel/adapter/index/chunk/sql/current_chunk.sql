SELECT EXISTS (
    SELECT 1
    FROM chunks c
    JOIN sources s ON s.id = c.source_id
    WHERE c.id = ? AND s.path = ? AND unhex(c.hash) = ?
);

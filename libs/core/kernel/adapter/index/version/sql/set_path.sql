UPDATE text_versions
SET path = ?, lost_time = 0
WHERE vault = ? AND file = ?;

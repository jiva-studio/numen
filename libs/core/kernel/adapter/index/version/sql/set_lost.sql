-- The version is filed at no file from the time on.
UPDATE text_versions
SET path = '', lost_time = ?
WHERE vault = ? AND file = ?;

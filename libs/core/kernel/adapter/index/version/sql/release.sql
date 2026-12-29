-- The versions filed at a path, or at everything under it, wait for a file that has their root.
UPDATE text_versions
SET path = ''
WHERE vault = ?
  AND (path = ? OR (path >= ? AND path < ?));

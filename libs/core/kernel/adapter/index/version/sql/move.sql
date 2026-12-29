-- The versions filed at a path, or at everything under it, filed at the path their files now have. Each row keeps
-- what its path holds past the folder that moved.
UPDATE text_versions
SET path = ? || substr(path, ?)
WHERE vault = ?
  AND (path = ? OR (path >= ? AND path < ?));

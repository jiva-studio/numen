DELETE FROM vectors
WHERE hash = unhex(?1)
  AND NOT EXISTS (SELECT 1 FROM chunks WHERE hash = ?1)
  AND NOT EXISTS (SELECT 1 FROM plugin_passages WHERE hash = ?1);

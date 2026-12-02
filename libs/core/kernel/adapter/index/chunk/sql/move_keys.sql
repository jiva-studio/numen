-- What recognizes each source at these paths at another path: its kind, the
-- identifier of its note, its size and the hash of its bytes.
--
-- The paths arrive as a JSON array. A path the index holds no source at is absent
-- from the answer.
SELECT s.path, s.kind, COALESCE(n.identifier, ''), s.size, COALESCE(s.content_hash, '')
FROM sources s
LEFT JOIN notes n ON n.source_id = s.id
WHERE s.vault_id = ? AND s.path IN (SELECT value FROM json_each(?))
ORDER BY s.path;

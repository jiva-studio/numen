INSERT INTO plugin_passages (source_row, selector, start, length, hash, author, written_at, group_id, ordinal)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

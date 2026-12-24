INSERT INTO plugin_passages (source_row, selector, start, length, hash, author, written_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

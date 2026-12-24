INSERT INTO plugin_passages (source_row, selector, start, length, hash, author, written_at, run_id, turn_no)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- Each title row is addressed by its source ID.
DELETE FROM titles_fts WHERE rowid IN (SELECT id FROM sources WHERE vault_id = ?);

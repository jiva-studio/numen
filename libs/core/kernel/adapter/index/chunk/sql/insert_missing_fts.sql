-- A kept chunk that has become a leaf is indexed for its words; one already indexed is left as it is.
INSERT INTO chunks_fts (rowid, text) SELECT ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM chunks_fts WHERE rowid = ?1);

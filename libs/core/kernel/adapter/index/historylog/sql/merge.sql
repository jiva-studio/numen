-- Writes the entry into the one before it, unless that one is in a file of the history.
UPDATE history SET hash_after = ?, time = ? WHERE id = ? AND file = '';

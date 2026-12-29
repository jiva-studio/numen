-- Puts an entry that is in no file into the file ?1, not before the instant ?2.
UPDATE history SET file = ?1, time = max(time, ?2) WHERE id = ?3 AND (file = '' OR file GLOB '[?]*')
RETURNING id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, reverts_change_set, ulid;

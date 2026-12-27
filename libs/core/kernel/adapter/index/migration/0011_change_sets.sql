-- The entries written together are one change set. An agent run passes its id as the change set of its writes, and
-- an undo records its own writes as a change set that names the one it reverts.
ALTER TABLE history RENAME COLUMN run TO change_set;

ALTER TABLE history ADD COLUMN reverts_change_set TEXT NOT NULL DEFAULT '';

DROP INDEX history_by_run;

CREATE INDEX history_by_change_set ON history (vault_id, change_set);

CREATE INDEX history_by_reverted_change_set ON history (vault_id, reverts_change_set);

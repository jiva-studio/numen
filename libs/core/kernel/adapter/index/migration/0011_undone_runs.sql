-- Whether an undo of the agent run has gone over the entry, so the run is not offered to be undone again.
ALTER TABLE history ADD COLUMN is_run_undone INTEGER NOT NULL DEFAULT 0;

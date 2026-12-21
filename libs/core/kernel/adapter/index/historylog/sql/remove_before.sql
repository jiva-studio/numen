-- Drops the entries of every vault recorded before the instant, in Unix nanoseconds.
DELETE FROM history WHERE time < ?;

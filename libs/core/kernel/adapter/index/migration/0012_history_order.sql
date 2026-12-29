ALTER TABLE history ADD COLUMN ulid TEXT NOT NULL DEFAULT '';

UPDATE history SET ulid = (
    SELECT substr(digits, ((ms >> 45) & 31) + 1, 1)
        || substr(digits, ((ms >> 40) & 31) + 1, 1)
        || substr(digits, ((ms >> 35) & 31) + 1, 1)
        || substr(digits, ((ms >> 30) & 31) + 1, 1)
        || substr(digits, ((ms >> 25) & 31) + 1, 1)
        || substr(digits, ((ms >> 20) & 31) + 1, 1)
        || substr(digits, ((ms >> 15) & 31) + 1, 1)
        || substr(digits, ((ms >> 10) & 31) + 1, 1)
        || substr(digits, ((ms >> 5) & 31) + 1, 1)
        || substr(digits, ((ms >> 0) & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
        || substr(digits, (random() & 31) + 1, 1)
    FROM (SELECT '0123456789ABCDEFGHJKMNPQRSTVWXYZ' AS digits, history.time / 1000000 AS ms)
);

CREATE UNIQUE INDEX history_by_ulid ON history (ulid);

CREATE INDEX history_by_time ON history (vault_id, time);

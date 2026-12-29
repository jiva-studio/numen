-- The texts filed at the entries of the provider wait for a file that has their root: the vault forgets the files,
-- and nobody deleted them.
UPDATE text_versions
SET path = ''
WHERE EXISTS (
    SELECT 1 FROM absent_files a
    WHERE a.vault_id = text_versions.vault AND a.path = text_versions.path AND a.provider = ?
);

-- Sources of one kind whose text was not extracted by any recipe now in use.
--
-- There is a recipe for every reader, because what took the text out is part of
-- what produced the offsets, and a vault holds files of more than one format.
-- A reader ending in a slash accepts all sizes of its cut.
SELECT path
FROM sources
WHERE vault_id = ? AND kind = ?
  AND NOT EXISTS (
      SELECT 1 FROM json_each(?) AS accepted
      WHERE recipe = accepted.value
         OR (substr(accepted.value, -1) = '/' AND substr(recipe, 1, length(accepted.value)) = accepted.value)
  )
ORDER BY path
LIMIT ?;

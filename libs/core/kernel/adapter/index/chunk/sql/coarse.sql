-- The coarse pass: the nearest chunks in one vault, plugin sources left out.
--
-- The vault and the sources are constrained inside the query: a
-- nearest-neighbour search answers with the whole table's best k. The cross join
-- keeps the sources of the vault outermost.
SELECT chunk_id, distance
FROM chunks_vec
WHERE coarse MATCH vec_bit(?)
  AND vault_id = ?
  AND k = ?
  AND chunk_id IN (
      SELECT c.id
      FROM sources s
      CROSS JOIN chunks c ON c.source_id = s.id
      WHERE s.vault_id = ? AND s.kind <> 'plugin'
  )
ORDER BY distance;

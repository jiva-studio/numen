SELECT change_set, reverts_change_set, time, id FROM (
    SELECT change_set, reverts_change_set, time, id,
        row_number() OVER (PARTITION BY change_set, reverts_change_set ORDER BY time DESC, id DESC) AS place
    FROM history
    WHERE vault_id = ? AND reverts_change_set <> ''
)
WHERE place = 1;

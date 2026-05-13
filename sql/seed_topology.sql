INSERT INTO nodes (id, host, port, dbname, username, password, shard_ids)
VALUES
    ('node-1', 'postgres-node-1', 5432, 'postgres', 'postgres', 'postgres', ARRAY[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15]),
    ('node-2', 'postgres-node-2', 5432, 'postgres', 'postgres', 'postgres', ARRAY[16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31]),
    ('node-3', 'postgres-node-3', 5432, 'postgres', 'postgres', 'postgres', ARRAY[32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47])
ON CONFLICT (id) DO UPDATE SET
    host = EXCLUDED.host,
    port = EXCLUDED.port,
    dbname = EXCLUDED.dbname,
    username = EXCLUDED.username,
    password = EXCLUDED.password,
    shard_ids = EXCLUDED.shard_ids;

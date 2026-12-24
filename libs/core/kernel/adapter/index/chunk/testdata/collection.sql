-- Isolated test fixture for the collection adapter.
CREATE TABLE vaults (id INTEGER PRIMARY KEY, identifier TEXT NOT NULL UNIQUE);
CREATE TABLE vectors (hash BLOB NOT NULL, recipe TEXT NOT NULL, embedding BLOB NOT NULL,
                      UNIQUE (hash, recipe));
CREATE TABLE coarse_recipe (id INTEGER PRIMARY KEY, recipe TEXT NOT NULL);
CREATE TABLE vector_recipes (recipe TEXT PRIMARY KEY, name TEXT NOT NULL, width INTEGER NOT NULL);
CREATE TABLE chunks (hash TEXT NOT NULL);
INSERT INTO coarse_recipe VALUES (1, 'first');
INSERT INTO vector_recipes VALUES ('first', 'model', 2), ('second', 'model', 2);

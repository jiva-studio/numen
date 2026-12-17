-- Listing and deleting the vectors of one recipe reads them by recipe.
CREATE INDEX vectors_by_recipe ON vectors (recipe);

-- The name and the width of the source each recipe was fitted for. The recipe is opaque, so its name is kept beside it.
CREATE TABLE vector_recipes (
    recipe TEXT    NOT NULL PRIMARY KEY,
    name   TEXT    NOT NULL,
    width  INTEGER NOT NULL
) WITHOUT ROWID;

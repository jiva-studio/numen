SELECT name, recipe, size, modified, is_own, is_current FROM vector_file WHERE vault_id = ? ORDER BY name;

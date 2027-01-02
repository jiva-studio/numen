# Search relevance

Results of search by meaning below the threshold are left out. Open **Search relevance** in the settings of the Search Relevance plugin.

- Unrelated notes appear: switch to **Manual** and raise the threshold.
- An expected note is missing: lower it, or use **Check a query**: type a search and press **Check** to see the best match and whether it passes.
- **Auto** (default) measures the threshold on your vault. **Recalculate** measures again.
- **Manual**: a slider from 0.05 to 0.95. It applies to the current model only.

## Limits

- Measuring needs at least 20 indexed notes. Until then the starting value of the model is used.
- It needs search by meaning to be running.
- The threshold does not change search by words.

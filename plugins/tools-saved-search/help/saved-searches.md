# Saved searches

A saved search is a note of `type: search`. Its body holds one query in a fenced block `numen-query`; text outside the block is free. Opening the note shows the results, which follow the changes of the vault. **Create saved search** makes one. Saved searches are on the computer only.

````markdown
---
type: search
---

Passages about rivers in the books folder.

```numen-query
meaning("how a river changes its course") && path.startsWith("books/")
```
````

## Query

- Text: `words("river NOT lake")` finds passages with the words; quote a phrase, end a word with `*`, join with `AND`, `OR`, `NOT`, `NEAR`. `meaning("heat transfer")` finds passages close in meaning.
- Join conditions with `&&`, `||` and `!`, and group with parentheses.
- Filters: `kind == "note"` (also `audio`, `video`, `image`, `file`, `pdf`), `path.startsWith("books/")`, `title.startsWith("Lecture")`, `modified >= date("2026-01-01")`, `property("status") == "done"`, `hasProperty("source")`, `hasHeading("Summary")`, `hasLinkTo("Entropy")`, `isChildOf("Physics")`.
- Stages, after the condition in parentheses: `.top(10)`, `.sortBy("modified")`, `.rerank("question")`.

````markdown
---
type: search
---

```numen-query
(words("tide") && kind == "note").top(10)
```
````

Functions added by plugins, such as tags and tasks, work in a query too.

## Limits

- A note with no `numen-query` block, two of them or an empty one shows a problem and does not run.
- A query with an error keeps the last good results.
- `meaning` needs an embedding model, and `.rerank` a reranking connection.

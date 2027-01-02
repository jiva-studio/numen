# Tags

Tags are written in the frontmatter under the key `tags`, as a list or as one tag.

```markdown
---
tags: [Projects/Web, River]
---
```

```markdown
---
tags:
  - River
---
```

- A slash nests tags: `Projects/Web` is under `Projects`, and a note with it counts for both.
- Case does not matter: `River` and `river` are one tag. A leading `#` is dropped, and so are spaces around each level.
- In YAML an unquoted `#` starts a comment, so write tags without it.

## Limits

- A `#tag` in the text of a note is not a tag of the note. Only the frontmatter key `tags` is read.

## Commands

On the computer, **Set tags** on a note, and **Delete tag** in the command palette, which removes a tag from every note that has it. On the phone, write the frontmatter.

## Finding notes by tag

```
hasTag("Projects")
hasTagExactly("Projects")
hasAnyTag()
```

`hasTag` includes the nested tags, `hasTagExactly` does not.

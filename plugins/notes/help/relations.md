# Parents, children and jumps

Relations between notes, drawn in the plex, are written in the frontmatter, the block between `---` lines at the start of a note.

```markdown
---
title: Entropy
links:
  - to: '[[Thermodynamics]]'
    role: parent
  - to: '[[Disorder]]'
    role: jump
    label: argues against
    marker: arrow
---
```

Put `[[...]]` in quotes: YAML reads unquoted brackets as a list.

## Keys of a link

- `to`, required: the name of a note, with or without `[[ ]]`.
- `role`, required: `parent`, `child`, `jump`, `ref` or `attachment`.
- `label`: words drawn along the line. `note`: why the link exists. `type`: a category.
- `marker`: `arrow` draws an arrowhead at the note in `to`. There is no other marker.

## How it works

- `role: parent` with `to: B` in note A says that B is above A. The same as `role: child` with `to: A` in B; write one of the two.
- `jump` is a sideways link. Siblings are notes with a shared parent and are not written.
- A `[[wikilink]]` in the text is a `ref`. The plex shows it only when its References setting is on.
- An entry with no `to`, no `role`, or an unknown role or marker is ignored and reported as a problem of the note.

## Other keys

`title` is the name shown for the note; without it the file name is shown. `tags` are the tags of the note. `id` is written by the app; do not change it.

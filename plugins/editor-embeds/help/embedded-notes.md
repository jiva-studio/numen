# Embedded notes

Show a whole note, or one of its sections, inside another note. Put the embed on its own line.

```markdown
![[Survey log]]
```

```markdown
![[Survey log#Conditions]]
```

The first shows the whole note, the second only the text under the heading **Conditions**. A plain `[[Survey log]]` is a link and shows no content.

The name is found as a link finds it: the file name without `.md`, or a path such as `![[field/Survey log]]`.

## Sections

- The section is the text under the heading, up to the next heading of the same or a higher level. The heading line itself is not shown.
- The heading is matched by its whole text, ignoring case. The first match is used.
- `![[Note#A#B]]` does not pick a heading inside a heading, and `![[Note#^id]]` does not pick a block.
- A heading inside a quote or a list cannot be picked.

## Editing

Text edited inside the embed is saved to the note it comes from. In a read-only note the embed is read-only.

## Messages

**Note not found**, **Section not found** and **Circular reference** (a note that embeds itself, directly or through others) take the place of the content.

Images also start with `!`: a target with an image extension, such as `![[pier.png]]`, is shown as an image.

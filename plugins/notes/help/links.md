# Links between notes

```markdown
[[Thermodynamics]]
[[Thermodynamics|the laws of heat]]
[[Thermodynamics#Second law]]
[[physics/Thermodynamics]]
```

The name is the file name without `.md`, or a path from the vault folder or from the folder of the note. Case does not matter. The `title` in the frontmatter is not used to find a note. When several notes have the name, the nearest one is opened. The text after `|` is what the link shows.

## Following a link

On the computer, click the link with Cmd (Ctrl on Windows and Linux) held. On the phone, tap it while reading. Typing `[[` suggests notes, and `[[Note#` suggests headings.

## Limits

- A link with `#Heading` opens the note; it does not jump to the heading.
- `[[#Heading]]` alone is not a link.
- A link to a note that does not exist does not create it.
- Links inside code spans and code blocks are not links.
- A file name with `#`, `|`, `://` or `]]` cannot be linked by name.
- Renaming or moving a note inside Numen updates the links that would break. A change made outside the app does not.
- A Markdown link `[text](file.md)` does not count as a relation between notes; only `[[...]]` and the frontmatter do.

# Embedded notes

Show a note or one of its sections inside another note. Edit the text in place and save it to the source note.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="The Conditions section of Survey log inside Lake survey" src="screenshots/survey-light.webp">
</picture>

## Include a note

Put the embed on its own line. The exclamation mark displays the note where a regular wiki link would open it.

```markdown
![[Survey log]]
```

## Include a section

Add `#` and the heading. This example shows the text under **Conditions** in **Survey log**.

```markdown
![[Survey log#Conditions]]
```

The section ends at the next heading of the same or a higher level. Edit the text inside the embed to update that part of the source note. The surrounding sections stay in the source note.

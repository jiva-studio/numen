# Tables

Edit Markdown tables cell by cell. Add rows and columns while keeping the table visible.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="A three-column table of survey stations, depths and times" src="screenshots/survey-light.webp">
</picture>

## Make a table

Use the first row for headings and the second for alignment. A colon on the right aligns the depth column to the right. Put colons on both sides to center a column.

```markdown
| Station | Depth (m) | Time |
| --- | ---: | --- |
| North shore | 1.2 | 08:00 |
| Pier | 4.5 | 09:30 |
| Island | 3.0 | 10:15 |
```

## Edit a cell

Click or tap a cell and type. Use **Tab** to move to the next cell or **Shift+Tab** to go back. Press **Tab** in the last cell to add a row. **Escape** returns to the note.

Use the **+** below the table to add a row or the **+** at the right edge to add a column. Numen saves the result as Markdown.

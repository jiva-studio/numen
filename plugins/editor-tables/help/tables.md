# Tables

A table is a header row, a line of dashes under it, and the data rows.

```markdown
| Station     | Depth (m) | Time  |
| ----------- | --------: | :---: |
| North shore |       1.2 | 08:00 |
| Pier        |       4.5 | 09:30 |
```

A colon in the line of dashes sets the alignment: `:---` left, `---:` right, `:---:` centre. Write a pipe inside a cell as `\|`:

```markdown
| Command | Meaning    |
| ------- | ---------- |
| a \| b  | either one |
```

The outer pipes are optional.

## Editing in the app

The note shows the table as a grid, not as source. Click or tap a cell and type. **Tab** goes to the next cell, **Shift+Tab** back, **Enter** to the cell below, and **Escape** returns to the note. **Tab** in the last cell adds a row. The **+** below the table adds a row and the **+** at its right edge adds a column. The grid has no button that removes a row or a column.

## Limits

- Without the line of dashes the lines are not a table.
- A cell is one line of plain text. Bold, links, images, formulas and `<br>` in a cell are shown as written.

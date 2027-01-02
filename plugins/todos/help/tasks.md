# Tasks

A task is a list item with a checkbox, in any note. The checkbox is `[ ]` for open and `[x]` for done.

```markdown
- [ ] Call the dentist
- [ ] (A) Send the invoice due:2026-12-01
- [ ] Prepare the talk +conference @laptop #speaking due:2026-12-10
- [x] Book the hotel done:2026-11-20
```

`*`, `+` and numbers such as `1.` also make list items. A task may be indented under another item or sit in a quote. The checkbox is followed by a space and some text.

## Fields

Each field is one word of the line.

- Priority: `(A)` as the first word, or `pri:A`. One capital letter, A is the highest.
- Due date: `due:YYYY-MM-DD`. Done date: `done:YYYY-MM-DD`, added when the task is ticked.
- Project: `+name`. Context: `@name`. A `#tag` is coloured in the editor and stays part of the text.

Only the first `due:`, `done:` and `pri:` of a line count. A field inside a code span or a link is text.

## Ticking

Click the checkbox in the note or in the **Tasks due** widget. Ticking adds `done:` with the date of today; unticking removes it.

## Finding tasks in search

`hasOpenTask()`, `hasDoneTask()`, `hasTaskOverdue()`, `hasTaskDueToday()`, `hasTaskDueWithin(7)`, `hasTaskDueBefore("2026-12-31")`, `hasTaskWithoutDue()`, `hasTaskProject("name")`, `hasTaskContext("name")`, `hasTaskPriority("A")`, `hasTaskText("text")`.

## Limits

- Recurring tasks do not work: a task with `rec:` is listed but cannot be ticked.
- `due:tomorrow` or `due:1.12.2026` is not a date. Typing `due:` in the editor suggests dates and writes `YYYY-MM-DD`.
- Lines in code blocks, HTML comments and the frontmatter are not tasks.
- The Todos plugin is on the computer only.

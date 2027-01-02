# Templates

A template is a note that matches a mask of the **Template masks** setting, by default `Templates/**, **/*.template.md`: any note in the folder `Templates` at the root of the vault, or any note named `*.template.md`. Subfolders of `Templates` are groups in the picker.

To use one: right-click a folder, **New**, **New note from template**, or run that command from the palette. Pick the template, then type the name of the new note. Templates are on the computer only.

## Language

Actions go between double braces, in the text and in the frontmatter (Go `text/template`).

```text
---
type: meeting
created: {{ date "YYYY-MM-DD" }}
client: {{ prompt "Client" "Acme" | yaml }}
---
# {{ .title }} with {{ prompt "Client" "Acme" }}

{{ if eq (select "Kind" "call" "visit") "visit" }}Address:{{ end }}
Next week: {{ addDays 7 | date "dddd, D MMMM" }}
```

Values: `.title` (name of the new note), `.folder`, `.id`, `.now`, `.vars` (answers by label: `.vars.Client`).

Asking: `prompt "Label" "default"` asks for a line of text; `select "Label" "a" "b"` asks to pick one. One label is asked once.

Dates: `date "format"`, `time "format"`, `addDays n`, `addMonths n`, `weekday`. Format tokens: `YYYY YY MMMM MMM MM M DD D dddd ddd HH H hh h mm m ss s A a`; `[text]` is copied as it is.

Text: `upper`, `lower`, `title`, `slug`, `default`, `trunc`, `join`, `split`, `replace`, `trim`, `yaml`, `uuid`, `list`, `dict`.

```text
# {{ date "dddd, D MMMM YYYY" }}

Yesterday: [[{{ addDays -1 | date "YYYY-MM-DD" }}]]
Tomorrow: [[{{ addDays 1 | date "YYYY-MM-DD" }}]]
Slug: {{ .title | slug }}
```

## Limits

- A literal `{{` is written `{{ "{{" }}`.
- A name that does not exist is an error, and no note is made.
- `printf`, `print`, `println`, `html`, `js` and `call` are not available.
- A template reads no files and no network.
- Write text into the frontmatter through `yaml`, which quotes it.
- A question under an `if` that the default answers do not reach is not asked, and the note is not made.
- The `id` of a template is replaced in the new note.
- At most 256 KiB of template and 1 MiB of output.

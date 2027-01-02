# Decks and card models

A card model declares the fields of a card and how it is shown. A deck holds the cards. Both are notes, told apart by `type` in the frontmatter. **Create card model** and **Create deck** make them.

## Card model

```markdown
---
type: card-model
fields:
  - Name
  - Height
---

## Recognise

### Front

{{Name}}

### Back

<b>Height:</b> {{Height}}
```

Each `##` heading is one template with a `### Front` and a `### Back`, and each template shows every card once. `{{Field}}` takes the exact field name. The first field names the card. `{{` cannot be escaped.

## Deck

```markdown
---
type: deck
---

# Animals

## Llama

[[Animal]]

### Name

Llama

### Height

about 1.1 m
```

- `#` starts a section. It has only a name.
- `##` starts a card. Its heading is the first line of the first field.
- The first paragraph under it is a lone `[[wikilink]]` to the card model.
- `###` is a field name, and the text under it is the value.
- A card heading may end with ` ^` and 10 characters, the card id. Do not write or change it; the app adds it. Keep it when editing or moving a card.

## Values are HTML

Markdown does not work in a value: `**bold**`, `[[links]]`, `![[embeds]]`, `$formulas$` and diagrams are not processed. Use tags.

```markdown
<b>bold</b>, <i>italic</i>, <ul><li>one</li></ul>, <h4>small heading</h4>
```

- A line with no tag around it keeps its line break.
- A value cannot hold a Markdown heading of level 1 to 3.
- Scripts, styles, frames, SVG, MathML, audio, video and forms are removed.
- `style` keeps only colour, background colour, font, text alignment, text decoration and vertical alignment.
- A link may point to `http`, `https`, `mailto` or `tel`. An `<img>` with a web address shows nothing.

## Review

Flashcards are on the computer only. **Space** turns the card over, **1** to **4** answer Again, Hard, Good and Easy, **u** takes back the last answer and **Escape** leaves.

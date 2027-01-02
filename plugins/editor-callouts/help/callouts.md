# Callouts

A callout is a quote whose first line starts with `[!type]`.

```markdown
> [!warning] Ice on the lake
> Do not walk past the pier.
```

## Types

`note`, `info`, `tip`, `warning`, `danger`, `quote` and `todo` each have an icon. Any other word of letters, digits, `_` and `-` is accepted and gets the icon of `note`.

```markdown
> [!tip]
> Measure at the same hour every day.
```

With nothing after `[!type]`, the type name is the title. With text after it, that text is the title.

## Folding

`-` after `]` makes a callout that opens folded, `+` one that opens unfolded. Click or tap the icon to fold or unfold it.

```markdown
> [!note]- Raw readings
> 1.2, 1.3, 1.1
```

```markdown
> [!info]+ Method
> A weighted line, three casts per station.
```

## Limits

- `[!type]` must be at the start of the first line of the quote.
- A space must separate `]` (or `]-`, `]+`) from the title: `[!note]Title` is an ordinary quote.
- Every line of the body starts with `>`.
- A callout with no body does not fold.

# Callouts

Give a blockquote a title and an icon. Fold longer notes to leave just the title visible.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="Three callouts in a note, with the field notes folded" src="screenshots/survey-light.webp">
</picture>

## Write a callout

Start a line with `> [!tip]` and add a title. Prefix each line of the body with `>`.

```markdown
> [!tip]+ Weather
> Take the first reading before the wind picks up.

> [!warning] Shallow water
> Keep the boat clear of the rocks near the pier.

> [!note]- Field notes
> The water was still at the start of the survey.
```

The type in brackets sets the icon and color. Try `note`, `info`, `tip`, `warning`, `danger`, `quote` or `todo`. With no title, Numen shows the type as the title.

Put `+` after the closing bracket to start expanded or `-` to start folded. Click or tap the icon to show or hide the body. Without a sign, the body stays visible.

# Presets: how a deck is scheduled

A preset is a note of `type: preset`; its settings are frontmatter keys. **Create preset** makes one.

```markdown
---
type: preset
goal: minutes_a_day
minutes_a_day: 20
new_a_day: 8
reviews_a_day: 45
retention: 0.87
load:
  sat: 50
  sun: 0
even_load: true
---
```

A deck names its preset in its own frontmatter:

```markdown
---
type: deck
links:
  - to: Sanskrit
    role: ref
    type: preset
---
```

A deck with no preset uses the defaults. **Open preset** opens the preset of a deck.

## Keys

| Key             | Meaning                                                      | Default         |
| --------------- | ------------------------------------------------------------ | --------------- |
| `goal`          | `minutes_a_day`, `retention` or `by_date`: what limits a day | `minutes_a_day` |
| `minutes_a_day` | 0 to 1440                                                    | 20              |
| `by_date`       | the day to have learned the cards, `YYYY-MM-DD`              | none            |
| `new_a_day`     | 0 to 9999                                                    | 10              |
| `reviews_a_day` | 0 to 9999                                                    | 200             |
| `retention`     | 0.70 to 0.99                                                 | 0.90            |
| `learned`       | `interval` or `retention`                                    | `interval`      |
| `interval`      | days, 1 to 365                                               | 21              |
| `counts`        | `cards` or `shows`                                           | `cards`         |
| `backlog`       | per cent of a day for overdue cards first, 0 to 100          | 100             |
| `load`          | per cent for `mon` to `sun`, 0 to 100                        | 100 each        |
| `even_load`     | `true` or `false`                                            | `true`          |

A value outside its range is not used; the default applies and the note shows a problem. The hour a day of review starts is the setting **Day starts at**, not a preset key.

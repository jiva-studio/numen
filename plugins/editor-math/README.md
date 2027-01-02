# Math

Write formulas with KaTeX in a sentence or on a separate line.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="The mean depth of a lake, shown as an inline formula and a fraction" src="screenshots/survey-light.webp">
</picture>

## Inline and display math

Wrap a short expression in single dollar signs. For a larger equation, place a pair of dollar signs on a line above and below the formula.

```markdown
The mean depth is $d = (d_1 + d_2) / 2$.

$$
d = \frac{1.2 + 4.5}{2} = 2.85\,\text{m}
$$
```

You can also use a fenced block with the language `math`.

````markdown
```math
\sum_{i=1}^{n} x_i
```
````

Place the cursor in a formula to edit its source. Move outside it to see the typeset result.

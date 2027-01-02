# Math

Formulas are written in LaTeX and drawn by KaTeX. The note keeps the source; the caret inside a formula shows it.

## In a sentence

Put one `$` on each side, on one line:

```markdown
The depth is $d = vt$ at the pier.
```

## On its own lines

```markdown
$$
\int_0^1 x^2 \, dx = \frac{1}{3}
$$
```

`$$x^2$$` on one line, even inside a sentence, is drawn as a display formula too. A fenced block with the language `math` does the same:

````markdown
```math
E = mc^2
```
````

## What is not a formula

- `$` followed by a space does not open a formula, and a `$` after a space does not close one.
- A closing `$` followed by a digit does not close one, so `$20 and $30` is no formula.
- A single `$` formula cannot run over two lines.
- `$$` needs its closing `$$` before the next blank line, so a display formula has no blank line inside.
- Inside a code span or a code block nothing is a formula. Write `\$` for a dollar sign.
- A table cell shows the source; formulas are not drawn there.
- Commands that load or link outside content, such as `\href` and `\includegraphics`, do not work.

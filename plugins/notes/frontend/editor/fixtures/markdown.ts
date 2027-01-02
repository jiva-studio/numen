/**
 * Marked-up text with one of everything in it.
 *
 * Every construct the editor draws appears here once, so a story shows the
 * whole vocabulary and a change that breaks one of them is visible.
 */

export const MARKED_UP = `# Entropy

Some of this is **strong**, some *slanted*, some ~~struck out~~, and some is
\`inline code\`. A link goes to
[somewhere](https://example.invalid/vault "a title"), and
<https://example.invalid/plain> is on its own.

## What follows from it

> A quotation, which keeps its own line
> for as long as it runs.

- a bullet
- another one
  - and one below it
- [ ] something to do
- [x] something done

1. first
2. second

---

### Code

\`\`\`go
func main() {
	// Nothing here is measured twice.
	name := "entropy.md"
	fmt.Println(name)
}
\`\`\`

\`\`\`python
def neighbours(thing):
    return [link.to for link in thing.links]
\`\`\`
`

# Mermaid

Draw diagrams from Mermaid text in a Markdown code block. Edit the source in the note to change the diagram.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="A flowchart showing the route from the shore to the pier and island" src="screenshots/survey-light.webp">
</picture>

## Draw a route

Start a fenced code block with the language `mermaid`. In this example, `LR` lays out the route from left to right and each arrow connects two stops.

````markdown
```mermaid
flowchart LR
  Shore --> Pier
  Pier --> Island
  Island --> Shore
```
````

Move the cursor out of the block to see the diagram. Click or tap it to edit the source. A diagram fits the width of the note; the button at the top right of a wide one shows it at full size. Change `LR` to `TD` for a top-to-bottom layout.

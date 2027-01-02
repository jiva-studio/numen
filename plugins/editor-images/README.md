# Images

Show pictures from anywhere in your vault. Paste an image, drop a file into the editor or link to a picture you already have.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/survey-dark.webp">
  <img alt="A lake picture displayed in the survey note" src="screenshots/survey-light.webp">
</picture>

## Link to a picture

Use a Markdown path relative to your note or a wiki link with a path from the vault root.

```markdown
![The lake at sunrise](../photos/lake.png)
![[photos/lake.png]]
```

For a unique filename, `![[lake.png]]` is enough. When several files have the same name, Numen looks for the nearest one. Include the folder to choose a particular file.

## Set the width

Add a vertical bar and the width in pixels. The image keeps its proportions.

```markdown
![The lake at sunrise|480](lake.png)
![[photos/lake.png|480]]
```

## Add a file

Paste a picture, drop a file into a note or run **Insert image**. Numen saves the imported file next to the note and writes a relative Markdown link. A different file with the same name gets a numbered suffix such as `lake-2.png`.

**Find images not linked from notes** lists unreferenced images in the vault.

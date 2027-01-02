# Images

```markdown
![Pier at dawn](pier.png)
![Pier at dawn|300](pier.png)
![](<field photos/pier.png>)
![[pier.png]]
![[pier.png|300]]
```

`|300` after the alt text or the file name sets the width in pixels. There is no way to set the height.

## Where the file is found

- In `![](...)` the path is relative to the folder of the note. A path starting with `/` starts at the vault folder. A path with spaces goes in `<...>` or has `%20` for each space.
- `![[name.png]]` without a folder finds the file by name anywhere in the vault, the one nearest to the note. With a folder, as `![[photos/pier.png]]`, the path starts at the vault folder; `./` and `../` start at the folder of the note.
- A web address, `![](https://example.org/pier.png)`, is loaded from the web.

## File types

png, jpg, jpeg, gif, webp, svg, avif, bmp, ico, tiff, tif, heic, heif.

## Adding an image

Paste or drop an image into a note, or run **Insert image** on the computer. On the phone, paste it. The file is saved next to the note and a link is written. **Find images not linked from notes** lists the images no note uses.

## Limits

- A file outside the vault cannot be shown: no `file:` paths, drive letters or `../` above the vault folder.
- A missing file shows the source text.
- `![[Note#Heading]]` embeds a part of a note, not an image.

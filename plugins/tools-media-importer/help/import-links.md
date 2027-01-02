# Save a web link

A link note is a note whose frontmatter has `type: link` and the address under `url`. Only `http` and `https` addresses work.

## Ways to make one

- Command **Import link**, then type the **Web address**. The note is named after the address.
- Drag a link from a browser onto a folder in the file tree. A new note is named after the page title. Its text is fetched at once, and for YouTube the video is downloaded too.
- Agent tool `url_import` with `url`, optional `folder` and `downloadVideo`. It fetches the published text before it returns.

An address that already has a link note in the vault opens that note; no second one is made. Tracking parameters such as `utm_*`, `fbclid` and `si`, and the `#fragment`, are ignored when addresses are compared.

## What is fetched

- YouTube: the captions of the video. Needs yt-dlp.
- Any other page: the prose of the article, not the whole page with its layout and pictures.

Write your own notes about the page in separate notes that link to the link note.

## Limits

- Captions and downloads of videos work for YouTube only. A video on another site is read as an article page.
- **Import link** makes the note without fetching text. Run **Download captions** on it afterwards.
- A page that publishes no readable text gets a note with no text.

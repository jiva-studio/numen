# Download video or audio

Right-click a link note in the file tree and choose **Download media**, then pick:

- **Video**: saved as MP4 where the site allows.
- **Audio**: the sound alone.

The download runs in the background and shows in the list of tasks. The Media Viewer plays it.

The agent can only download video, with `url_import` and `downloadVideo: true`. For sound alone, ask the person to run **Download media** and pick **Audio**.

**Delete media** removes the download from the note. Link notes of the same address share one download, and the file is deleted when no link note uses it.

## Settings of Media Importer

- **Maximum download size**: in MB, 500 by default, `0` for no limit.
- **yt-dlp** and **ffmpeg**: paths to these programs. Empty means the installed program is used, or a copy downloaded on first use.

## Limits

- Only YouTube videos can be downloaded. The command offers nothing for other sites.
- Addresses in a local network are refused.
- A certificate error means yt-dlp does not trust the site: update yt-dlp, or add the authority of your proxy or antivirus to the system certificate store. Certificate checks cannot be turned off.

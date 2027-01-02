# Web Embeds

Watch a video or read an embeddable web page inside a note. Each embed keeps a link to its original address.

<!-- more -->

## YouTube

Put the video on its own line. Use the same image syntax as in [Obsidian](https://obsidian.md/help/embed-web-pages).

```markdown
![](https://www.youtube.com/watch?v=NnTvZWp5Q7o)
```

Short links such as `https://youtu.be/NnTvZWp5Q7o` and links to Shorts and live videos also work. The player uses YouTube's privacy-enhanced domain. To keep an ordinary link, write `[Video](https://youtu.be/NnTvZWp5Q7o)`.

## Web pages

Put a single iframe with just its `src` on a line by itself, with a blank line above and below it. For example, this embeds an OpenStreetMap map.

```html
<iframe src="https://www.openstreetmap.org/export/embed.html?bbox=13.37,52.51,13.39,52.52&amp;layer=mapnik"></iframe>
```

Select the line above the frame to edit its source. Use **Open in browser** when a website refuses embedding, a player is unavailable or the page is outside the permitted sites.

## Permitted sites

The plugin loads frames from the exact HTTPS origins in `contributes.frameOrigins` in its manifest. It currently declares `https://www.youtube-nocookie.com` and `https://www.openstreetmap.org`. A note cannot add a site to the list.

To add a site, the plugin publisher adds its origin such as `https://maps.example.org` to that manifest and rebuilds the plugin. The desktop window reads the declared origins when it opens. On Android and iOS the page policy is built from the manifests of the plugins shipped with the app, so the updated plugin needs a new app package. The site must also allow the page to be embedded.

The plugin constructs frames from validated addresses. It ignores iframe markup with additional attributes. The page receives only the frame permissions declared by the plugin. YouTube requires a referrer from the embedding window. A WebView that suppresses its referrer can prevent playback. Use **Open in browser** in that case.

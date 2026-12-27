# Play listing screenshots

Takes the phone screenshots of the Google Play listing of Numen Notes from the stories of the phone, and frames each under its caption.

```
node tools/store-shots/make.mjs                      # every scene, en-US
node tools/store-shots/make.mjs --scene plex         # one scene
node tools/store-shots/make.mjs --locale de-DE       # the captions of another locale
node tools/store-shots/make.mjs --frame-only         # frame the screens already taken again, without Storybook
```

The screens a run takes stay in `out/raw/<locale>/` of this tool, which git ignores. A change to the frame, its backdrop or a caption needs only `--frame-only`: it frames those screens in a few seconds without starting Storybook or building anything; a missing screen fails the run with its name. Take the screens again with a run without the flag when a story changes.

The phone screens' Storybook uses `@numen/ui`, `@numen/workbench` and `@numen/mobile-ui` through their builds: run `npm run build` in `libs/ui/components`, then in `libs/ui/workbench` and `libs/ui/mobile`, first. The run starts the Storybook of `apps/mobile/notes/ui` and stops it afterwards; `STORYBOOK_PHONE_SCREENS_PORT` names one already running. `CHROME_PATH` names the browser; Playwright's own Chromium is used without it.

## Scenes and captions

`scenes.json` lists the scenes in the order the listing shows them. A scene names a story and the Storybook that draws it (a key of `BOOKS` in `tools/ci-stories/stories.mjs`):

```json
{ "name": "note", "story": "screenshots-phone-google-play-home-screen--a-note", "book": "phoneScreens", "theme": "dark" }
```

The stories are in the `*.shots.stories.ts` files titled `Screenshots/Phone/Google Play/<name>`. The check `ts/story-ids` of `tools/checks` fails a scene whose story its Storybook does not declare.

The picture shows the story once its `play` function has finished, in the light theme unless `theme` names `dark`. Change what a picture shows by changing the story. The data is the invented notebook vault of `apps/mobile/notes/ui/src/testing/home`.

`captions.json` holds the caption of each scene by Play locale code: two lines split by `\n`, three to six words, at most 30 characters, the words drawn in terracotta between asterisks. `badges.json` holds the badges beside the phone of each scene: the side of the phone, the height on it from 0 at its top to 1 at its foot, and the text by locale. A run stops before taking anything when a scene of the locale has no caption or one that breaks these rules, or a badge without a text in the locale.

The frame is the backdrop of the Numen Pro promo video held still: a sage desk with pages of notes at the video's size, more of them on the tall picture, a light middle and the grain of paper. The caption is set in the ink of the promo over a soft light area, its stressed words in terracotta. The phone has its dark frame and a soft shadow; the badges of the scene are placed on its edges. The feature graphic uses the same backdrop, with the six pages where the video has them.

## What a run writes

| Path                                                                             | What                                                                                                      |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| out/raw/<locale>/ of this tool                                                   | The screens, 1080 by 2340 (9:19.5), not committed.                                                        |
| `apps/mobile/notes/fastlane/metadata/android/<locale>/images/phoneScreenshots/`  | The framed pictures, 1080 by 1920, which fastlane uploads as the phone screenshots.                       |
| `apps/mobile/notes/fastlane/metadata/android/<locale>/images/featureGraphic.png` | The feature graphic, 1024 by 500, drawn by a full run from `title.txt` and `short_description.txt` there. |

The listing texts, `title.txt`, `short_description.txt` and `full_description.txt`, are written by hand in the folder of the locale. `alt-texts.json` holds the alternative text of each screenshot by locale; fastlane uploads none, so they are entered in the Play Console.

A file is named by its place in the listing and its scene, `01-plex.png`. A full run removes the pictures of the listing folder that no scene writes.

Google Play takes two to eight phone screenshots, PNG or JPEG, up to 8 MB each, each side between 320 and 3,840 pixels; 9:16 at 1080 by 1920 is the size it recommends.

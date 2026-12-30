# Store listing screenshots

Takes the phone screenshots of the Google Play and App Store listings of Numen Notes from the stories of the phone, and frames each under its caption.

```
node tools/store-shots/make.mjs                      # every scene for Google Play, en-US
node tools/store-shots/make.mjs --store app-store    # every scene for the App Store
node tools/store-shots/make.mjs --scene plex         # one scene
node tools/store-shots/make.mjs --locale de-DE       # the captions of another locale
node tools/store-shots/make.mjs --frame-only         # frame the screens already taken again, without Storybook
```

The screens a run takes stay in `out/raw/<store>/<locale>/` of this tool, which git ignores. A change to the frame, its backdrop or a caption needs only `--frame-only`: it frames those screens in a few seconds without starting Storybook or building anything; a missing screen fails the run with its name. Take the screens again with a run without the flag when a story changes.

The phone screens' Storybook uses `@numen/ui`, `@numen/workbench` and `@numen/mobile-ui` through their builds: run `npm run build` in `libs/ui/components`, then in `libs/ui/workbench` and `libs/ui/mobile`, first. The run starts the Storybook of `apps/mobile/notes/ui` and stops it afterwards; `STORYBOOK_PHONE_SCREENS_PORT` names one already running. `CHROME_PATH` names the browser; Playwright's own Chromium is used without it.

The application, the status bar and the emoji of the badges are drawn in the fonts of the system, so take all the pictures of a store on one computer. The committed ones have Inter as the system font.

## Scenes and captions

`scenes.json` lists the scenes in the order the listing shows them. A scene names a story and the Storybook that draws it (a key of `BOOKS` in `tools/ci-stories/stories.mjs`):

```json
{ "name": "note", "story": "screenshots-phone-google-play-home-screen--a-note", "book": "phoneScreens", "theme": "dark" }
```

The stories are in the `*.shots.stories.ts` files titled `Screenshots/Phone/Google Play/<name>`. The check `ts/story-ids` of `tools/checks` fails a scene whose story its Storybook does not declare.

The picture shows the story once its `play` function has finished, in the light theme unless `theme` names `dark`. Change what a picture shows by changing the story. The data is the invented notebook vault of `apps/mobile/notes/ui/src/testing/home`.

`captions.json` holds the caption of each scene by Play locale code: two lines split by `\n`, three to six words, at most 30 characters, the words drawn in terracotta between asterisks. `badges.json` holds the badges beside the phone of each scene: the side of the phone, the height on it from 0 at its top to 1 at its foot, and the text by locale. `tops` gives a badge another height in one store, by the name of the store. A run stops before taking anything when a scene of the locale has no caption or one that breaks these rules, or a badge without a text in the locale.

The frame is the backdrop of the Numen Pro promo video held still: a sage desk with pages of notes at the video's size, more of them on the tall picture, a light middle and the grain of paper. The caption is set in the ink of the promo over a soft light area, its stressed words in terracotta. The phone has its dark frame and a soft shadow; the badges of the scene are placed on its edges. The feature graphic uses the same backdrop, with the six pages where the video has them.

The App Store picture is taller. Its phone takes 79% of the width, the caption is a little larger than on Google Play and the badges have the same size. The space above the caption, below it and below the phone is even, and the desk has three more pages. The screen is the one of a 6.3-inch iPhone, 402 by 874 points, drawn with its safe areas, and the frame adds the status bar, the Dynamic Island and the home indicator.

## What a run writes

| Path                                                                             | What                                                                                                      |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| out/raw/<store>/<locale>/ of this tool                                           | The screens, 1080 by 2340 for Google Play and 1206 by 2622 for the App Store, not committed.              |
| `apps/mobile/notes/fastlane/metadata/android/<locale>/images/phoneScreenshots/`  | The framed pictures, 1080 by 1920, which fastlane uploads as the phone screenshots.                       |
| `apps/mobile/notes/fastlane/metadata/android/<locale>/images/featureGraphic.png` | The feature graphic, 1024 by 500, drawn by a full run from `title.txt` and `short_description.txt` there. |
| `apps/mobile/notes/fastlane/screenshots/ios/<locale>/`                           | The framed pictures for the App Store, 1320 by 2868.                                                      |

The listing texts of Google Play, `title.txt`, `short_description.txt` and `full_description.txt`, are written by hand in the folder of the locale. `alt-texts.json` holds the alternative text of each screenshot by locale; fastlane uploads none, so they are entered in the Play Console.

A file is named by its place in the listing and its scene, `01-plex.png`. A full run removes the pictures of the listing folder that no scene writes.

Google Play takes two to eight phone screenshots, PNG or JPEG, up to 8 MB each, each side between 320 and 3,840 pixels; 9:16 at 1080 by 1920 is the size it recommends.

The App Store takes one to ten screenshots of a size of the iPhone, PNG or JPEG without transparency. 1320 by 2868 is the size of the large display with Dynamic Island (6.9 inches), and App Store Connect scales it down for the smaller iPhones ([Screenshot specifications](https://developer.apple.com/help/app-store-connect/reference/app-information/screenshot-specifications/)).

## The App Store texts

`apps/mobile/notes/fastlane/metadata/ios/<locale>/` holds a file for each text, and `copyright.txt` is one folder up. `node tools/store-shots/checkListing.mjs` checks them and the pictures: every text is there and within the length App Store Connect takes, the addresses are pages of numen.md, no text names another phone system or shop, and the pictures have the right size. The workflow `notes-ios-app-store-listing.yml` runs it before it sends the listing.

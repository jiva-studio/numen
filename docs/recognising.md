# How a document's pages are read

What a model reads off the pages of a scanned document, where it is kept, and what is done to it afterwards. Recognition is the plugin `engines-ocr` (`md.numen.engines.ocr`): it gives each recognition to the core as a positioned text version of the file, which is what the window shows and the index splits into chunks. The core keeps the text in `.numen/texts/`; the plugin keeps the progress of a recognition that has not ended in its own folder of the vault's store, `.numen/md.numen.engines.ocr/`.

## The record of one recognition

A recognition is one file, `<hash>.json`, where the hash is the SHA-256 of the file's path in the vault:

| Field        | What it holds                                                                                                                                   |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `path`       | the path of the file read                                                                                                                       |
| `inputHash`  | the content hash of the bytes read                                                                                                              |
| `recipe`     | which layout, line and recognition models read it, and at what resolution                                                                       |
| `pageCount`  | how many pages the file has                                                                                                                     |
| `pages`      | for each page read so far, its parts: a run of text, the rectangles it was read from as fractions of the page, and the section a heading starts |
| `isComplete` | whether every page is read                                                                                                                      |

```mermaid
graph TD
    FILE["the scanned file"]
    RECORD[".numen/md.numen.engines.ocr/*.json<br/>pages, parts, rectangles"]
    VERSION[".numen/texts/<br/>the text version"]
    TEXT["the text a chunk is a place in"]

    FILE -->|"engines-ocr reads it"| RECORD
    RECORD -->|"PutVersion: key recognition, with its text"| VERSION
    VERSION -->|"the core reads the text"| TEXT
```

## What the text holds

The text of a page is its parts in reading order. Each block the layout model found is split at the start of each of its lines, so every part has the rectangle of its line; a block with no lines found is one part with no rectangle. Each block ends with a blank line. The core reads the text a page at a time, and each part has the index of its page and its rectangles, so a chunk split from the text maps to a place on a page.

A record that holds no text once every page is read is deleted, and no version is reported: the file falls back to its own text layer.

## How a page is named

A page is identified by its position in the file, and the pane a person reads it in opens at that number.

The page numbers printed on the paper are not used as page names. The page-label dictionary a born-digital PDF may carry is not read.

An EPUB is the exception. A book made for a screen has no pages of its own, so the page breaks it records from the printed edition it was set from are the only page names it has, and a page of one is identified by its label.

## Sections

A block that the layout model labels a heading starts a section, named by the heading's text. The section is stored on the first part of the block, and is never inferred from the recognised words.

The line boundary found by the detector cuts into the letters, so a found line is widened by eighteen pixels of the image the detector reads before it is read.

## Proofreading

A page was printed before it was scanned, so the recognition can be corrected against the printed original. Proofreading is done by the proofreading plugin: a person requests it from the file's menu, and the corrected text is a version made from the recognition, which stays as it was read. While the OCR plugin is off, that version is dead with the recognition it was made from. How a proofreader is prompted, what format its reply must have and what causes a reply to be rejected is described in [Proofreading](proofreading.md).

## A run

The `recognizeMode` setting selects automatic recognition. `off` disables it. `whenNoTextLayer` accepts images and PDFs with no text on any page. A PDF containing both text and scanned pages is skipped as a whole. `always` accepts every supported file. In either active mode the plugin recognizes files added or changed since the cursor that have no live OCR version: it declares the activation event `onFilesChanged` and reads the feed on each `onFilesChanged:<vault id>` event, and over the shown vault when it starts with the setting on and when the setting is turned on. On the first run, and when the feed resets, it reads every scan of the feed. A scan moved or renamed keeps its text, which the core moves with it, and is not recognized again; a recognition that had not ended when the plugin stopped starts again on its next run. A scan that changes while it is recognized is recognized again when that run ends. A person can request any scan from its menu. A run nobody requested skips a file whose record is complete for its current bytes. A run waits in the host's queue, with a person's request before work nobody requested (a run from the feed is work nobody requested), and shows its progress as a task.

Recognition resumes where it stopped: the record is written after every eight pages, and a run whose record was made from the same bytes with the same recipe continues from the first page that the record does not contain. A record made from other bytes or by other models restarts from the first page. The version is reported once every page is read.

A scan whose recognition failed, or from which nothing could be read, is not recognized automatically again while its bytes are the same: the record keeps the reason, and a person's request removes it and tries again from where the failed run stopped.

A file being recognised is not started again while its run is in progress.

## Settings

The plugin's settings are specific to it: `dpi`, the resolution a page is drawn at before it is read (300), `language`, the recognition model (`auto`, `cyrillic`, `latin`, `ch`), and `customModelPath` and `customDictPath`, a recognition model and its character dictionary supplied by the person. A change to any of them reopens the recogniser for the next page. The settings of proofreading are in [Proofreading](proofreading.md).

---
title: Settings reference
description: Every key numen.json can hold, section by section, generated from the application itself.
---

Every key `numen.json` can hold. The pages under Settings say which of these are worth touching and why; this one lists every key.

The first level of the file is the version `v`, the owner `app` for the settings of the application, and one object for each plugin, named by the plugin's id. Each heading below is either a section of `app` or the id of a plugin. The keys under a section of `app` are written the way they are written inside that section — `textScale` under `app.appearance` is `app.appearance.textScale` if you write it out in full. The keys under a plugin id are the keys of that plugin's object.

A key you leave out keeps its default, so a file naming one setting is a complete file. A key numen does not know, a value of the wrong type or a number outside its range is ignored with a notice, and the file is not rewritten because of it. Under `app.agent`, each program an agent plugin lists has a section named after it, `app.agent.<program>`, holding `command` and `model`; what a program's plugin reads for itself, such as `readsHooksAndSkills` for Claude Code (see [the agent page](/agent/)), is a setting of that plugin in its own object, named by its id. A row with no kind beside it is a group holding the keys under it.

Two things are not settings and are not in here: which files count as notes, and what a vault's own folder is called. Both are set on the command line, by [`numen`](/cli/#where-it-puts-things).

<!-- BEGIN AUTOGEN -->
| | | |
| --- | --- | --- |
| `v` | a number | the format version of the file. Nothing reads it yet. |
| `app` |  | holds the settings of the application. |
| `<plugin id>` |  | holds the settings of one plugin, next to its `enabled`. |

### `app.appearance`

| | | |
| --- | --- | --- |
| `theme` | text | the stylesheet the window is drawn with. The name of an installed theme. |
| `mode` | text | which half of a color pair the theme is read as. A theme that declares light and dark itself leaves this nothing to choose. One of `system`, `light`, `dark`. |
| `language` | text | the language the application is shown in. One of `system`, `en`, `ru`. |
| `tabsPosition` | text | tabs go above or below each pane's content in all windows. One of `top`, `bottom`. |
| `interfaceScale` | a number | scale of controls and interface text. 1 is the default. From 0.8 to 2. |
| `textScale` | a number | scale of book and document text. 1 is the default. From 0.8 to 1.75. |

### `app.naming`

| | | |
| --- | --- | --- |
| `syncTitleAndFilename` | yes or no | renaming one also renames the other. |

### `app.performance`

| | | |
| --- | --- | --- |
| `profile` | text | how much of the hardware indexing and models may use. One of `eco`, `low`, `balanced`, `high`, `maximum`. |
| `disableDmabufRenderer` | yes or no | on Linux the webview can pass finished frames to the screen through GPU buffers (DMABUF, the fastest way) or through ordinary memory. With this on, ordinary memory is used, which avoids drawing faults some graphics drivers and webview versions show, such as flicker, stale frames and vanishing elements, at the cost of a little more processor time on large repaints. Off by default: the launch rule nvidia-dmabuf-renderer already uses ordinary memory where the NVIDIA driver is loaded. Applies after a restart; has effect on Linux only. |

### `app.editor`

| | | |
| --- | --- | --- |
| `fontSize` | a number | size of editor text in px, whatever the interface size. From 10 to 32. |
| `lineHeight` | a number | height of a line of editor text as a multiple of the font size. From 1.2 to 2.4. |
| `fontFamily` | text | choose a preset or enter an installed font family. |
| `lineNumbers` | yes or no | number the lines in editors. |
| `highlightActiveLine` | yes or no | highlight the line containing the caret. |
| `softWrap` | yes or no | wrap long lines in editors instead of scrolling sideways. |

### `app.compute`

| | | |
| --- | --- | --- |
| `device` | text | auto keeps the default of each feature. An open session keeps its hardware until it closes. One of `auto`, `cpu`, `coreml`, `cuda`, `directml`, `rocm`. |

### `app.search`

| | | |
| --- | --- | --- |
| `reranking` | text | services that order the results of a query with a rerank stage by relevance, tried in order until one answers. Until the list is changed, it holds the rerankers detected on this machine; an emptied list uses none. |
| `rerankWindow` | a number | documents a rerank stage orders when the query names no window. From 1 to 500. |
| `maxReranked` | a number | most passages one rerank stage sends to the reranking service. From 1 to 2000. |
| `maxRerankedBytes` | a number | most bytes of one passage sent to the reranking service. From 256 to 32768. |
| `defaultLimit` | a number | results a query returns when it names no limit. From 1 to 100. |
| `maxLimit` | a number | most results one query returns. From 1 to 1000. |
| `candidatesPerCondition` | a number | passages the index returns for each meaning and words condition. From 1 to 5000. |
| `maxCandidates` | a number | most passages the query is applied to. From 1 to 10000. |
| `maxPathPrefixes` | a number | most path.startsWith conditions one query joins. From 1 to 64. |
| `mergeGapBytes` | a number | largest gap in bytes between passages of one file that join. From 0 to 4096. |
| `maxQueryBytes` | a number | most bytes of the text of one query. From 256 to 65536. |

### `app.logging`

| | | |
| --- | --- | --- |
| `level` | text | which entries are written to the application log. One of `error`, `warning`, `info`, `debug`. |

### `app.launch`

| | | |
| --- | --- | --- |
| `rules` | a list of rules | each rule has an id, a description, the conditions under when that must all hold, and the variables under set. A condition is one of { "os": "linux" }, { "env": "NAME" } (the variable is set), { "file": "/path", "equals": "text" }, { "userNamespaces": false } (unprivileged user namespaces can or cannot be made) and { "gpuDriver": "nvidia" } (the kernel has that driver loaded). A rule with the id of a built-in rule replaces it, and { "id": "...", "enabled": false } turns it off. A variable already set in the environment is never changed. A change applies after a restart. |

### `app.vaults`

| | | |
| --- | --- | --- |
| `folder` | text | a vault opened from the cloud gets a folder in it, named after the vault. Empty means the Documents folder of the system: the folder Documents in your home folder on macOS, the folder the system names for documents on Linux and the Documents known folder on Windows. |

### `app.keys`

| | | |
| --- | --- | --- |
| `credentialsFile` | text | without a reachable system keychain Numen keeps the keys in a file in its settings folder. Not chosen means Numen has not asked yet and will not store a key. Passphrase encrypts the file and asks for the passphrase at each start. Plain file leaves the keys readable by anyone who can read your files.. One of `unset`, `passphrase`, `plaintext`. |

### `app.history`

| | | |
| --- | --- | --- |
| `size` | a number | most megabytes the kept versions of notes take. From 10 to 100000. |
| `days` | a number | days a change stays in the history, 0 for no limit. From 0 to 3650. |
| `mergeSeconds` | a number | seconds within which saves of one note make one version. From 0 to 3600. |
| `maxNoteSize` | a number | most megabytes of a note whose versions are kept. From 1 to 100. |

### `app.shortcuts`

| | | |
| --- | --- | --- |
| `bindings` | a list of shortcuts | user shortcuts for application and plugin commands. An empty key removes the shortcut. |

### `app.speech`

| | | |
| --- | --- | --- |
| `provider` | text | turns dictation and recordings into text. When the chosen one cannot, another one does. The id of an installed plugin. |
| `language` | text | the language spoken in dictation and in recordings. A language tag, such as `pt-BR`. |

### `md.numen.account`

The settings of the plugin Numen Account.

| | | |
| --- | --- | --- |
| `server` | text | address of the account server this device signs in to. |

### `md.numen.agents.acp`

The settings of the plugin ACP Agents.

| | | |
| --- | --- | --- |
| `requestTimeout` | a number | seconds to wait for an answer or a new session; empty waits 120. From 1 to 3600. |

### `md.numen.agents.antigravity`

The settings of the plugin Antigravity Agent.

| | | |
| --- | --- | --- |
| `executablePath` | text | path to the Antigravity CLI; empty finds it automatically. |
| `requestTimeout` | a number | seconds to wait for the program to answer a request from a connection. Without a value, a request waits 120 seconds. From 1 to 3600. |

### `md.numen.agents.chat.history`

The settings of the plugin Chat History.

| | | |
| --- | --- | --- |
| `searchEnabled` | yes or no | make chat history searchable. |
| `toolsEnabled` | yes or no | let agents list saved chats. |

### `md.numen.agents.claude`

The settings of the plugin Claude Code Agent.

| | | |
| --- | --- | --- |
| `executablePath` | text | path to the Claude Code CLI; empty finds it automatically. |
| `readsHooksAndSkills` | yes or no | lets Claude Code read the hooks, skills, standing instructions in CLAUDE.md and plugins configured for this person. Off by default. A hook is a shell command Claude Code runs itself. What a vault contains is never read. |
| `requestTimeout` | a number | seconds to wait for the program to answer a request from a connection. Without a value, a request waits 120 seconds. From 1 to 3600. |

### `md.numen.agents.codex`

The settings of the plugin OpenAI Codex Agent.

| | | |
| --- | --- | --- |
| `executablePath` | text | path to the OpenAI Codex CLI; empty finds it automatically. |
| `requestTimeout` | a number | seconds to wait for the program to answer a request from a connection. Without a value, a request waits 120 seconds. From 1 to 3600. |

### `md.numen.agents.mcp.server`

The settings of the plugin Model Context Protocol Server.

| | | |
| --- | --- | --- |
| `port` | a number | port on 127.0.0.1 MCP clients connect to, at /mcp. From 1024 to 65535. |
| `token` | text | the bearer token MCP clients send with each request. The plugin makes one on its first start. An empty token rejects every request. |

### `md.numen.agents.numen`

The settings of the plugin Numen Agent.

| | | |
| --- | --- | --- |
| `temperature` | a number | lower is steadier, higher is more varied. From 0 to 1. |
| `maxSteps` | a number | most model requests one task may make. From 1 to 1000. |

### `md.numen.compute`

The settings of the plugin Numen Compute.

| | | |
| --- | --- | --- |
| `server` | text | address of the Numen Compute server. |
| `signInServer` | text | address of the server this device signs in to for Compute. |
| `transcribeAutomatically` | yes or no | transcribe every recording in the vault that has no transcript, while Speech recognition is set to Numen Compute. |

### `md.numen.connections.llm`

The settings of the plugin Language model services.

| | | |
| --- | --- | --- |
| `requestTimeout` | a number | seconds to wait; empty waits 120, or 60 for embeddings. From 1 to 3600. |

### `md.numen.engines.embeddings`

The settings of the plugin Vector Embeddings.

| | | |
| --- | --- | --- |
| `source` | text | where texts are turned into vectors. One of `local`, `connection`. |
| `model` | text | local embedding model from Hugging Face; it needs a profile. |
| `connections` | text | a new connection or model reindexes the vault. |
| `minChunkLength` | a number | the fewest characters a piece of text needs to get a vector. Shorter pieces are found by their words only. From 0 to 1000. |
| `chunkTokens` | a number | largest piece of a note, in tokens, that gets one vector. From 16 to 8192. |

### `md.numen.engines.ocr`

The settings of the plugin Document OCR.

| | | |
| --- | --- | --- |
| `model` | text | text recognition model. One of `pp-ocrv6-tiny`, `pp-ocrv6-small`, `pp-ocrv5-latin`, `pp-ocrv5-eslav`, `pp-ocrv5-cyrillic`, `pp-ocrv5-devanagari`, `pp-ocrv5-greek`, `custom`. |
| `customModelPath` | text | paddleOCR text recognition model in ONNX format. |
| `customDictPath` | text | a UTF-8 text file with one character per line. Leave it empty when the model carries its own dictionary. |
| `dpi` | text | resolution a page is rendered at before recognition. One of `150`, `200`, `300`, `400`, `600`. |
| `recognizeMode` | text | recognize new and changed files in the vault. One of `off`, `whenNoTextLayer`, `always`. |

### `md.numen.engines.speech`

The settings of the plugin Speech Recognition.

| | | |
| --- | --- | --- |
| `transcribeAutomatically` | yes or no | transcribe every recording in the vault that has no transcript, while Speech recognition is set to On this device. |

### `md.numen.engines.transcription`

The settings of the plugin Audio Transcription.

| | | |
| --- | --- | --- |
| `model` | text | downloaded from Hugging Face. Parakeet v3 recognizes 25 European languages, Parakeet v2 English only. One of `parakeet-tdt-0.6b-v3-int8`, `parakeet-tdt-0.6b-v2-int8`. |
| `transcribeAutomatically` | yes or no | transcribe every recording in the vault that has no transcript. |

### `md.numen.readers.pdf`

The settings of the plugin PDF Reader.

| | | |
| --- | --- | --- |
| `defaultZoom` | text | zoom a PDF opens at. One of `page`, `width`, `100%`. |

### `md.numen.sync`

The settings of the plugin Numen Sync.

| | | |
| --- | --- | --- |
| `server` | text | address of the server this device syncs with. |
| `signInServer` | text | address of the server this device signs in to. |
| `syncIntervalSeconds` | a number | seconds between the checks of this device for changes while it cannot hear from the server. While it can, the server names each change, and this device checks every vault about once an hour. |
| `removalDelaySeconds` | a number | how long a removed file is watched before the removal is sent. |
| `epochRootKey` | text | 64 hex digits. The key vouches for the restore announcements of that server and never counts for the default server. |
| `downloadOnDemand` | yes or no | notes and small images are downloaded at once. Files already on this device stay. |

### `md.numen.todos`

The settings of the plugin Todos.

| | | |
| --- | --- | --- |
| `ignoredFolders` | a list of text | paths from the vault root, such as templates, archive/old. A note below one of them is skipped. |
| `hideFields` | yes or no | a task line keeps its markers (due:, done:, pri:, +project, @context, #tag), but they are drawn only while the cursor is on that line. |
| `showOverdue` | yes or no | lists and counts the open tasks due before today in the popup of the widget. |
| `showToday` | yes or no | lists and counts the open tasks due today in the popup of the widget. |
| `showNextWeek` | yes or no | lists and counts the open tasks due in the six days after today in the popup of the widget. |
| `showNoDate` | yes or no | lists and counts the open tasks with no due date in the popup of the widget. |

### `md.numen.tools.media.importer`

The settings of the plugin Media Importer.

| | | |
| --- | --- | --- |
| `ytDlp` | text | path to the yt-dlp program. |
| `ffmpeg` | text | path to the ffmpeg program. |
| `captions` | text | preferred caption languages, comma-separated. |
| `automaticCaptions` | yes or no | use auto-generated captions when a site has no others. |
| `downloadCaptionsAutomatically` | yes or no | download captions or the article of link notes without them. |
| `copyMaxSizeMb` | a number | largest video to download, in MB; 0 for no limit. From 0 to 100000. |

### `md.numen.tools.proofreading`

The settings of the plugin LLM Proofreading.

| | | |
| --- | --- | --- |
| `proofreadAutomatically` | yes or no | proofread every transcript and recognized text that has none. |
| `connections` | text | services and agents, tried in order until one answers. |
| `batchSize` | a number | lines per model request. From 1 to 500. |
| `overlap` | a number | lines shared by neighboring batches. From 0 to 100. |
| `inFlight` | a number | parallel model requests per call. From 1 to 32. |
| `maxEditDistance` | a number | largest edit distance of a correction from its line. From 0 to 1. |

### `md.numen.tools.saved.search`

The settings of the plugin Saved Search.

| | | |
| --- | --- | --- |
| `refreshMinutes` | a number | minutes a saved search whose tab is closed waits after its last run before an index change runs it again; 0 runs it at once. A saved search whose tab is open, and a change of its query, run at once. |
| `defaultFolder` | text | folder of the vault, relative to the vault folder, that saved_search_create puts a note in when the agent names no folder; empty is the vault folder. |

### `md.numen.tools.templates`

The settings of the plugin Templates.

| | | |
| --- | --- | --- |
| `templates` | text | a note whose path matches a mask is a template. * stands for part of a name, and ** for any number of folders. Under a mask that starts with a folder, each subfolder is a group. |

### `md.numen.tools.updater`

The settings of the plugin Update Notifier.

| | | |
| --- | --- | --- |
| `channel` | text | which builds are announced. Unset follows this build. One of `stable`, `nightly`, `custom`. |
| `endpoint` | text | required. Address of latest.json for the Custom channel. |
| `checkIntervalHours` | a number | hours between two update checks. From 1 to 168. |

### `md.numen.views.agent.chat`

The settings of the plugin Agent Chat.

| | | |
| --- | --- | --- |
| `connections` | text | agents. |

### `md.numen.views.file.tree`

The settings of the plugin File Tree Explorer.

| | | |
| --- | --- | --- |
| `sortBy` | text | how files and folders are ordered in the tree. One of `name`, `modified`. |
| `slots` | text | choose which entries of each slot are shown, and in what order. |

### `md.numen.views.flashcards.studio`

The settings of the plugin Flashcards Studio.

| | | |
| --- | --- | --- |
| `dayStartTime` | text | the time a review day starts, as HH:MM up to 12:00. Any other value uses 04:00. |

### `md.numen.views.plex.graph`

The settings of the plugin Plex Graph.

| | | |
| --- | --- | --- |
| `references` | text | show the notes linked in the text: the ones this note links to, the ones that link to it, both, or none. One of `off`, `outgoing`, `incoming`, `both`. |
| `activateCreated` | yes or no | a note created from the plex through the quick link or the menu becomes the note in the middle. Off: the plex stays on the note it was on. |
| `activateLinked` | yes or no | a note linked from the plex becomes the note in the middle. Off: the plex stays on the note the link was drawn from. |
| `highlightLinks` | yes or no | highlight every line that joins a note while the pointer is over it. Off: only a line the pointer is over is highlighted. |
| `showPills` | yes or no | draw a pill behind each title. Off: the title alone. |
| `pillPaddingSides` | a number | space beside the title inside its pill. From 0 to 24. |
| `pillPaddingEnds` | a number | space above and below the title inside its pill. From 0 to 16. |
| `lineThickness` | a number | width of the lines between notes, in pixels. From 0.5 to 4. |
| `outlineThickness` | a number | width of the outline of a pill, in pixels. From 0.5 to 4. |
| `lineCurvature` | a number | how far lines bend; 0 is straight. From 0 to 1. |
| `focusSize` | a number | how much larger the note in the middle is drawn: its pill, title and icon. From 1 to 2.5. |
| `noteRoom` | a number | empty space around every note. From 0 to 40. |
| `alignToGrid` | yes or no | give every note of a side the room over its pill of the note with the most, so the pills of a row line up when notes carry views of different heights. Off: a note keeps only the room its own views need. |
| `animationLength` | a number | time to move to another note, in ms; 0 is instant. From 0 to 2000. |
| `slots` | text | choose which entries of each slot are shown, and in what order. |

### `md.numen.views.plex.headings.dropdown`

The settings of the plugin Plex Headings Dropdown.

| | | |
| --- | --- | --- |
| `headingLimit` | a number | most headings shown under a node. From 1 to 12. |

### `md.numen.views.plex.headings.inline`

The settings of the plugin Plex Headings Inline.

| | | |
| --- | --- | --- |
| `headingLimit` | a number | most headings shown under a node. From 1 to 12. |

### `md.numen.views.plex.related.names`

The settings of the plugin Plex Related Names.

| | | |
| --- | --- | --- |
| `namesPerNote` | a number | most names shown under and over a related note. From 1 to 12. |
| `showRelationArrows` | yes or no | an arrow before each name shows how its note is related. |

### `md.numen.views.statusBar`

The settings of the plugin Status bar.

| | | |
| --- | --- | --- |
| `slots` | text | choose which entries of each slot are shown, and in what order. |

### `md.numen.views.titleBar`

The settings of the plugin Title bar.

| | | |
| --- | --- | --- |
| `buttons` | text | where the bar draws the window buttons. macOS always draws them on the left. One of `mac`, `windows`, `none`. |
| `vaultPosition` | text | in the middle, the bar shows the application and the vault. At the left, it shows the vault before the commands and keeps the application in the middle. One of `center`, `left`. |
| `hideInFullscreen` | yes or no | hide the bar while the window is full screen. |
| `slots` | text | choose which entries of each slot are shown, and in what order. |
<!-- END AUTOGEN -->

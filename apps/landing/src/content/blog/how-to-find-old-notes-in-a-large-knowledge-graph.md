---
title: "How to Find Old Notes in a Crowded Knowledge Graph"
description: "You remember the idea but forgot the title. Follow one clue through Numen Plex, compare it with Obsidian’s local graph, and see how TheBrain-style links work in Markdown."
publishedAt: 2026-12-24
author: "Jiva Studio"
tags:
  - workflow
  - pkm
  - graph
  - obsidian
  - thebrain
  - markdown
  - plex
draft: false
video:
  title: "Finding and connecting notes in Numen Plex"
  src: https://dl.numen.md/promo/numen-plex-research.mp4
  poster: https://dl.numen.md/promo/plex-cover.webp
  captions: /blog/plex/numen-plex-research.en.vtt
  duration: 78.333
---

You remember reading that erasing a single bit of information releases heat. You want the original paper. Was it in your lecture notes, a reading list, or a folder on computing? You remember one word from the day you read it. **Entropy.**

That’s enough to start. Open the note on entropy and choose **Show in plex**. Numen puts that note in the middle and shows its neighbors. In the video, the note asks what happens when Maxwell’s demon clears its memory. Click **Maxwell’s demon** in the graph. Underneath it is the paper you were looking for, *Landauer 1961*.

You’ve found the source in two clicks, without knowing its title or where you filed it.

## Why the Obsidian graph gets hard to navigate

The [Obsidian graph view](https://obsidian.md/help/plugins/graph) gives you an overview of your vault. Its local graph narrows the view to one note and lets you choose how many links out to look. That helps until you open a well-connected note. At depth two, every note linked to your starting point brings along its own neighbors. [Obsidian users describe this problem](https://forum.obsidian.md/t/local-graph-in-list-form-to-navigate-large-local-graphs/16423/) even in the local graph.

When the graph gets crowded, the question changes. You can see that two notes are connected. **Which link takes you to the source, and which one takes you to an example?**

In Plex, you see the connections around one note at a time. Click a neighbor and the map redraws around it. The position of each note tells you what kind of connection you’re following.

## Three ways to follow an idea in Plex

Start with the paper in the middle. In the video, the file tree, Plex and the editor are linked. Each click selects the file on the left, moves the note to the center and opens its text on the right.

- **Child · What does this look like in practice?** Click the note below the paper to read how you could test the idea. Use the back arrow to return to the paper.
- **Parent · What question led me here?** Go up to the broader idea. In this case, you’re back at the question of what it costs to erase a memory.
- **Jump · Where else does this idea come up?** Follow the side link to heat engines. You can explore a different branch without putting one topic inside the other.

## A TheBrain-style Plex for Markdown notes

If you’ve used [TheBrain’s Plex](https://www.thebrain.com/blog/navigating-beyond-the-plex), these relationships will feel familiar. In Numen, the notes are plain Markdown files. The roles of the links you draw in Plex live in the `links` property at the top of each file. Open the file in a text editor and you can read the relationship there, too.

## Add a link while you’re reading

In the note on Maxwell’s demon, the word *heat* becomes a link when you write `[[Heat]]`. A node appears in the graph beside the note. You can follow that reference straight from the text or from Plex.

If you already have an Obsidian vault, open its folder in Numen with **Create vault**. Your existing wikilinks show up as references in Plex. You can start with one note and add a parent, child or jump wherever the relationship helps you find your way back. [See what carries over from Obsidian](/blog/moving-from-obsidian-to-numen).

## Give your next idea a place to live

Back at the paper, drag down from the **+** on the center node and name a new child note. In the demo, the paper stays in the middle until you click the new note. To work this way, turn off **Activate a created note** in the Plex Graph settings.

Now drag up from the new note to connect it to a broader topic. The same note can have more than one parent, so you can reach it from the paper or from the topic you’re studying.

Right-click the line to add a label and an arrow. A label like *Example of* tells you why you made the connection when you come back months later. Tags such as *Source* help you spot the paper among the other notes.

Once you’ve found the paper, ask your agent to create two child notes. One explains why erasing a bit releases heat. The other explains how temperature affects the minimum. Ask the agent to connect them with a jump. In the video, you can watch both notes appear in Plex as the agent writes them.

**[Explore Numen Plex](/features/plex/)** to see how to navigate and build a map around one note.

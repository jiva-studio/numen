import fs from "node:fs";
import path from "node:path";
import ts from "typescript";
import { BOOKS } from "../../../../ci-stories/stories.mjs";
import { readStories } from "../../../../shoot/shots.mjs";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";

const SCENES = "tools/store-shots/scenes.json";
const RECORDER = /^tools\/promo\/pro\/shoot[^/]*\.mjs$/;

/** The whole of a text is a story id: the title and the export, joined by two dashes. */
const STORY_ID = /^[a-z0-9]+(?:-[a-z0-9]+)*--[a-z0-9]+(?:-[a-z0-9]+)*$/;

/** The story a Storybook address names. */
const ADDRESS_ID = /[?&]id=([^&]+)/;

/** Whether a script calls the function `name`. */
export function isCalling(file, text, name) {
  const isCall = (node) => (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === name) || (ts.forEachChild(node, isCall) ?? false);
  return isCall(ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true));
}

/** The story ids a script names, each with its line: a literal that is an id, and the `id` of a literal address. */
export function readStoryIds(file, text) {
  const tree = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const ids = [];
  const visit = (node) => {
    if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddleOrTemplateTail(node)) {
      const id = STORY_ID.test(node.text) ? node.text : ADDRESS_ID.exec(node.text)?.[1];
      if (id) ids.push({ id, line: tree.getLineAndCharacterOfPosition(node.getStart(tree)).line + 1 });
    }
    ts.forEachChild(node, visit);
  };
  visit(tree);
  return ids;
}

/**
 * The scenes whose story the Storybook they name does not declare.
 *
 * @param {Array<{ name: string, story: string, book: string }>} scenes The scenes of the Play listing
 * @param {Map<string, string>} declared Every declared story id with its Storybook, as `readStories` answers
 */
export function findSceneFaults(scenes, declared) {
  return scenes
    .filter(({ story, book }) => declared.get(story) !== book)
    .map(({ name, story, book }) => ({ file: SCENES, line: 1, symbol: `scene ${name}: ${getStoryFault(story, book, declared)}` }));
}

function getStoryFault(id, book, declared) {
  const found = declared.get(id);
  if (found === undefined) return `no story has the id ${id}`;
  return found === "both" ? `two Storybooks declare ${id}` : `${id} is declared in the Storybook ${found}, not ${book}`;
}

/**
 * The faults of scripts that open stories: a script in which no id is read, an id no story has, and an id
 * another Storybook declares when the script belongs to one.
 *
 * @param {Array<{ file: string, text: string, book?: string }>} scripts The scripts, with their text and their Storybook
 * @param {Map<string, string>} declared Every declared story id with its Storybook
 */
export function findScriptFaults(scripts, declared) {
  return scripts.flatMap(({ file, text, book }) => {
    const ids = readStoryIds(file, text);
    if (ids.length === 0) return [{ file, line: 1, symbol: "names no story id as a literal" }];
    return ids
      .filter(({ id }) => !declared.has(id) || declared.get(id) === "both" || (book && declared.get(id) !== book))
      .map(({ id, line }) => ({ file, line, symbol: getStoryFault(id, book, declared) }));
  });
}

const readText = (file) => fs.readFileSync(path.join(REPO_ROOT, file), "utf8");

export async function verifySceneStoriesExist() {
  const scenes = JSON.parse(readText(SCENES));
  requireMatches("Scenes of the Play listing", scenes.length);
  failOnFindings("A scene of the Play listing names a story its Storybook does not declare", findSceneFaults(scenes, await readStories(REPO_ROOT)));
}

export async function verifyRecordedStoriesExist() {
  const scripts = listTrackedFiles().filter((file) => RECORDER.test(file)).map((file) => ({ file, text: readText(file) }));
  requireMatches("Recording scripts of the promo videos", scripts.length);
  failOnFindings("A recording script names a story no Storybook declares", findScriptFaults(scripts, await readStories(REPO_ROOT)));
}

export async function verifyKeyboardProofsExist() {
  const previews = Object.entries(BOOKS)
    .map(([book, folder]) => ({ book, file: `${folder}/.storybook/preview.ts` }))
    .filter(({ file }) => fs.existsSync(path.join(REPO_ROOT, file)))
    .map(({ book, file }) => ({ book, file, text: readText(file) }))
    .filter(({ file, text }) => isCalling(file, text, "reachCheck"));
  requireMatches("Storybooks with the keyboard walk", previews.length);
  failOnFindings("The keyboard walk of a Storybook is proved against a story it does not declare", findScriptFaults(previews, await readStories(REPO_ROOT)));
}

export const STORY_ID_VERIFIERS = [
  {
    id: "listing-scenes-name-stories",
    scope: "apps",
    module: "story-ids",
    name: "Every Scene of the Play Listing Names a Story Its Storybook Declares",
    run: verifySceneStoriesExist,
  },
  {
    id: "recording-scripts-name-stories",
    scope: "apps",
    module: "story-ids",
    name: "Every Recording Script of the Promo Videos Names Stories a Storybook Declares",
    run: verifyRecordedStoriesExist,
  },
  {
    id: "keyboard-proofs-name-stories",
    scope: "libs",
    module: "story-ids",
    name: "The Keyboard Walk of Each Storybook Is Proved Against a Story It Declares",
    run: verifyKeyboardProofsExist,
  },
];

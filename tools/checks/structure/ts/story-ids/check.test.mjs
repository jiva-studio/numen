import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findSceneFaults, findScriptFaults, isCalling, readStoryIds } from "./check.mjs";

const DECLARED = new Map([
  ["garden-shed--tools", "phoneScreens"],
  ["garden-shed--seeds", "plugins"],
  ["garden-shed--rakes", "both"],
]);

const script = (text) => ({ file: "tools/promo/pro/shootGarden.mjs", text });
const symbols = (findings) => findings.map((one) => one.symbol);

describe("the stories the scenes of the Play listing name", () => {
  it("passes a story its Storybook declares", () => {
    assert.deepEqual(findSceneFaults([{ name: "tools", story: "garden-shed--tools", book: "phoneScreens" }], DECLARED), []);
  });

  it("fails an unknown story, a story of another Storybook and a story two Storybooks declare", () => {
    const scenes = [
      { name: "spades", story: "garden-shed--spades", book: "phoneScreens" },
      { name: "seeds", story: "garden-shed--seeds", book: "phoneScreens" },
      { name: "rakes", story: "garden-shed--rakes", book: "phoneScreens" },
    ];
    assert.deepEqual(symbols(findSceneFaults(scenes, DECLARED)), [
      "scene spades: no story has the id garden-shed--spades",
      "scene seeds: garden-shed--seeds is declared in the Storybook plugins, not phoneScreens",
      "scene rakes: two Storybooks declare garden-shed--rakes",
    ]);
  });
});

describe("the stories a script names", () => {
  it("reads an id in a constant, in an argument and in an address", () => {
    const text = [
      "const STORY = 'garden-shed--tools'",
      "await openStory(browser, PHONE, 'garden-shed--seeds')",
      "await page.goto(`${process.env.PLUGINS}/iframe.html?id=garden-shed--rakes&viewMode=story`)",
      "await page.goto(`${PHONE}/iframe.html?id=${STORY}&viewMode=story`)",
    ].join("\n");
    assert.deepEqual(readStoryIds("shoot.mjs", text), [
      { id: "garden-shed--tools", line: 1 },
      { id: "garden-shed--seeds", line: 2 },
      { id: "garden-shed--rakes", line: 3 },
    ]);
  });

  it("reads no id in a comment, a flag or a style", () => {
    assert.deepEqual(readStoryIds("shoot.mjs", "// garden-shed--tools\nrun('--codec=h264', 'color: var(--numen-ink)')"), []);
  });

  it("passes a script whose stories are declared", () => {
    assert.deepEqual(findScriptFaults([script("open('garden-shed--tools')\nopen('garden-shed--seeds')")], DECLARED), []);
  });

  it("fails an id no story has, with its line, and an id in an address", () => {
    const text = "open('garden-shed--tools')\nopen('garden-shed--spades')\ngoto(`${BASE}/iframe.html?id=garden-shed--hoes&viewMode=story`)";
    assert.deepEqual(findScriptFaults([script(text)], DECLARED), [
      { file: "tools/promo/pro/shootGarden.mjs", line: 2, symbol: "no story has the id garden-shed--spades" },
      { file: "tools/promo/pro/shootGarden.mjs", line: 3, symbol: "no story has the id garden-shed--hoes" },
    ]);
  });

  it("fails a script in which no id is read", () => {
    assert.deepEqual(symbols(findScriptFaults([script("open(title + '--' + name)")], DECLARED)), ["names no story id as a literal"]);
  });

  it("finds a call and not an import, a comment or another name", () => {
    assert.equal(isCalling("preview.ts", "const preview = { afterEach: reachCheck(PROOF) }", "reachCheck"), true);
    assert.equal(isCalling("preview.ts", "import { reachCheck } from './check' // reachCheck(PROOF)\nreachChecks()", "reachCheck"), false);
  });

  it("fails a story of another Storybook when the script belongs to one", () => {
    const preview = { file: "apps/garden/.storybook/preview.ts", text: "const PROOF = { story: 'garden-shed--seeds', stops: 2 }", book: "phoneScreens" };
    assert.deepEqual(symbols(findScriptFaults([preview], DECLARED)), ["garden-shed--seeds is declared in the Storybook plugins, not phoneScreens"]);
  });
});

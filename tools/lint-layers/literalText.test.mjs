import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { Linter } from "eslint";
import { createBaseConfig } from "./base-eslint.mjs";

const config = createBaseConfig(import.meta.dirname, { useProjectService: false });

/** The lines the literal text rule reports in a component with the given script and template. */
function findLiteralTextLinesInSource(source, filename = "src/Part.vue") {
  return new Linter()
    .verify(source, config, { filename })
    .filter((message) => message.ruleId === "numen/no-literal-text")
    .map((message) => message.line);
}

/** The lines the literal text rule reports in a component with the given template. */
function findLiteralTextLines(template, filename = "src/Part.vue") {
  const source = `<script setup lang="ts">\nconst words = { save: 'Save' }\n</script>\n\n<template>\n${template}\n</template>\n`;
  return findLiteralTextLinesInSource(source, filename);
}

describe("the literal text rule", () => {
  it("fails a bare string in a template", () => {
    assert.deepEqual(findLiteralTextLines("<p>Nothing here</p>"), [6]);
  });

  it("fails a static aria-label, placeholder, alt, title and label", () => {
    const template = [
      '<button aria-label="Close" />',
      '<input placeholder="Search" />',
      '<img alt="Logo" />',
      '<div title="Menu" />',
      '<Field label="Name" />',
    ].join("\n");
    assert.deepEqual(findLiteralTextLines(template), [6, 7, 8, 9, 10]);
  });

  it("passes a words binding, in text and in an attribute", () => {
    assert.deepEqual(findLiteralTextLines('<p :title="words.save">{{ words.save }}</p>'), []);
  });

  it("passes a number, a punctuation only text and an empty element", () => {
    assert.deepEqual(findLiteralTextLines("<p>12</p>\n<p>/</p>\n<p>…</p>\n<p />"), []);
  });

  it("passes a slot", () => {
    assert.deepEqual(findLiteralTextLines('<Card><slot name="silence" /></Card>'), []);
  });

  it("fails a string literal in a mustache or a bound text attribute", () => {
    const template = [
      "<p>{{ 'Nothing here' }}</p>",
      "<p>{{ isOpen ? 'Close' : 'Open' }}</p>",
      "<p>{{ `Hello ${name}` }}</p>",
      '<button :aria-label="\'Close\'" />',
      '<div :title="isOpen ? \'Close\' : \'Open\'" />',
      '<input :placeholder="`Search ${query}`" />',
    ].join("\n");
    assert.deepEqual(findLiteralTextLines(template), [6, 7, 7, 8, 9, 10, 10, 11]);
  });

  it("passes a comparison literal in a mustache and a binding on a non-text attribute", () => {
    const template = [
      "<p>{{ status === 'ready' ? words.save : words.save }}</p>",
      '<div :class="isOpen ? \'open\' : \'closed\'" :title="status === \'ready\' ? words.save : words.save" />',
    ].join("\n");
    assert.deepEqual(findLiteralTextLines(template), []);
  });
});

describe("the literal text rule in a fixture", () => {
  it("fails, as a fixture component reads its text from words too", () => {
    assert.deepEqual(findLiteralTextLines("<p>Title bar</p>", "src/dialog/fixtures/DialogFrame.vue"), [6]);
  });
});

describe("the literal text rule in withDefaults", () => {
  it("fails a string literal default for a prop rendered in template text or accessible attributes", () => {
    const source = [
      '<script setup lang="ts">',
      "const props = withDefaults(",
      "  defineProps<{ keys?: string; play?: string; pause?: string; isPlaying?: boolean; searchName?: string; name?: string }>(),",
      "  {",
      "    keys: 'Press Escape to leave',",
      "    play: 'Play',",
      "    pause: 'Pause',",
      "    isPlaying: false,",
      "    searchName: 'Search',",
      "    name: 'Choices',",
      "  },",
      ")",
      "</script>",
      "<template>",
      "  <span>{{ keys }}</span>",
      '  <button :aria-label="props.isPlaying ? props.pause : props.play" />',
      '  <Popup :words="{ label: name, placeholder: searchName }" />',
      "</template>",
    ].join("\n");
    assert.deepEqual(findLiteralTextLinesInSource(source), [5, 6, 7, 9, 10]);
  });

  it("passes non-text defaults, empty strings and word references in withDefaults", () => {
    const source = [
      '<script setup lang="ts">',
      "const words = { menu: 'Menu' }",
      "withDefaults(defineProps<{ variant?: string; to?: string; placeholder?: string; name?: string }>(), {",
      "  variant: 'primary',",
      "  to: 'body',",
      "  placeholder: '',",
      "  name: words.menu,",
      "})",
      "</script>",
      "<template>",
      '  <div :class="variant" :data-to="to" :aria-label="name" :placeholder="placeholder" />',
      "</template>",
    ].join("\n");
    assert.deepEqual(findLiteralTextLinesInSource(source), []);
  });
});

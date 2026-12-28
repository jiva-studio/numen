import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findLocaleFaults } from "./check.mjs";

const EN = "plugins/garden/locales/en.json";
const RU = "plugins/garden/locales/ru.json";

const getFaultyFiles = (texts) =>
  findLocaleFaults(Object.entries(texts).map(([file, messages]) => ({ file, text: JSON.stringify(messages) }))).map((one) => one.file);

describe("the texts of a locales folder", () => {
  it("fails a text that is not valid ICU", () => {
    assert.deepEqual(getFaultyFiles({ [EN]: { "beds.create": "Create {name" } }), [EN]);
  });

  it("fails a language whose keys differ from English", () => {
    assert.deepEqual(getFaultyFiles({ [EN]: { "beds.title": "Beds" }, [RU]: {} }), [RU]);
  });

  it("fails a text whose parameters differ from English", () => {
    assert.deepEqual(getFaultyFiles({ [EN]: { "beds.create": "Create {name}" }, [RU]: { "beds.create": "Создать {title}" } }), [RU]);
  });
});

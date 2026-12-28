import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findLocaleFaults } from "./check.mjs";

const EN = "plugins/garden/locales/en.json";
const RU = "plugins/garden/locales/ru.json";
const MANIFEST = "plugins/garden/manifest.json";
const SHARING = "plugins/garden/sharing.json";

const GARDEN = { id: "org.example.garden", name: "Garden", contributes: { commands: [{ id: "beds.water", title: "command.beds.water" }] } };

const WATER = { "command.beds.water": "Water the beds" };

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

  it("fails a manifest whose text is not a key of en.json", () => {
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN, [EN]: WATER }), []);
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN, [EN]: {} }), [MANIFEST]);
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN }), [MANIFEST]);
  });

  it("fails a manifest whose entry of sharing.json has a text that is not a key of en.json", () => {
    const sharing = { contributes: { commands: [{ id: "beds.share", title: "command.beds.share" }] } };
    const plugin = { [MANIFEST]: GARDEN, [SHARING]: sharing };

    assert.deepEqual(getFaultyFiles({ ...plugin, [EN]: { ...WATER, "command.beds.share": "Share the beds" } }), []);
    assert.deepEqual(getFaultyFiles({ ...plugin, [EN]: WATER }), [MANIFEST]);
  });

  it("fails a setting whose English description is longer than one line", () => {
    const manifest = { id: "org.example.garden", settings: [{ key: "season", description: "setting.season.description" }] };
    const describe = (length) => ({ "setting.season.description": "a".repeat(length) });

    assert.deepEqual(getFaultyFiles({ [MANIFEST]: manifest, [EN]: describe(64) }), []);
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: manifest, [EN]: describe(65) }), [MANIFEST]);
  });

  it("fails a setting of the core whose text is not a key of its en.json", () => {
    const settings = "libs/core/kernel/adapter/settings/app.json";
    const english = "libs/core/kernel/internal/adapterlib/locales/en.json";
    const declared = { settings: [{ key: "editor.softWrap", title: "setting.editor.softWrap" }] };

    assert.deepEqual(getFaultyFiles({ [settings]: declared, [english]: { "setting.editor.softWrap": "Soft wrap" } }), []);
    assert.deepEqual(getFaultyFiles({ [settings]: declared, [english]: {} }), [settings]);
  });
});

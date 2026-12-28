import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findLocaleFaults } from "./check.mjs";

const EN = "plugins/garden/locales/en.json";
const RU = "plugins/garden/locales/ru.json";
const MANIFEST = "plugins/garden/manifest.json";
const SHARING = "plugins/garden/sharing.json";

const GARDEN = {
  id: "org.example.garden",
  name: "Garden",
  contributes: {
    commands: [
      { id: "beds.water", title: "Water the beds" },
      { id: "beds.weed", title: "Weed the beds" },
    ],
  },
};

const WATER = { "manifest.commands.beds.water.title": "Полить грядки" };
const WEED = { "manifest.commands.beds.weed.title": "Прополоть грядки" };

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

  it("fails a manifest key that names no text of the manifest", () => {
    const known = { ...WATER, ...WEED };
    const unknown = { "manifest.commands.beds.burn.title": "Сжечь грядки" };

    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN, [EN]: {}, [RU]: known }), []);
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN, [EN]: {}, [RU]: { ...known, ...unknown } }), [RU]);
  });

  it("fails a language without the key of a text of the manifest", () => {
    assert.deepEqual(getFaultyFiles({ [MANIFEST]: GARDEN, [EN]: {}, [RU]: WATER }), [RU]);
  });

  it("judges the manifest keys against the entries of sharing.json too", () => {
    const sharing = { contributes: { commands: [{ id: "beds.share", title: "Share the beds" }] } };
    const manifest = { ...WATER, ...WEED };
    const shared = { "manifest.commands.beds.share.title": "Поделиться грядками" };
    const unknown = { "manifest.commands.beds.burn.title": "Сжечь грядки" };
    const plugin = { [MANIFEST]: GARDEN, [SHARING]: sharing, [EN]: {} };

    assert.deepEqual(getFaultyFiles({ ...plugin, [RU]: { ...manifest, ...shared } }), []);
    assert.deepEqual(getFaultyFiles({ ...plugin, [RU]: manifest }), [RU]);
    assert.deepEqual(getFaultyFiles({ ...plugin, [RU]: { ...manifest, ...shared, ...unknown } }), [RU]);
  });

  it("judges the manifest keys of the core against its settings", () => {
    const settings = "libs/core/kernel/adapter/settings/app.json";
    const english = "libs/core/kernel/internal/adapterlib/locales/en.json";
    const russian = "libs/core/kernel/internal/adapterlib/locales/ru.json";
    const declared = { settings: [{ key: "editor.softWrap", title: "Soft wrap" }] };
    const known = { "manifest.settings.editor.softWrap.title": "Переносить строки" };
    const unknown = { "manifest.settings.editor.hardWrap.title": "Разбивать строки" };

    assert.deepEqual(getFaultyFiles({ [settings]: declared, [english]: {}, [russian]: known }), []);
    assert.deepEqual(getFaultyFiles({ [settings]: declared, [english]: {}, [russian]: { ...known, ...unknown } }), [russian]);
  });
});

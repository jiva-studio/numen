import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findTreeFaults, readStoryTitle } from "./check.mjs";

const NAMES = new Map([["tools-shed", "Garden Shed"]]);
const COMPONENT = "libs/ui/components/src/Shed.stories.ts";
const SHELL = "libs/ui/workbench/src/Shed.stories.ts";
const PLUGIN = "plugins/tools-shed/frontend/Shed.stories.ts";
const PLUGIN_SHOTS = "plugins/tools-shed/frontend/Shed.shots.stories.ts";
const PLUGIN_BOOK = "tools/plugin-stories/src/Shed.stories.ts";
const DESKTOP = "apps/desktop/notes/ui/src/Shed.stories.ts";
const PHONE_SHOTS = "apps/mobile/notes/ui/src/Shed.shots.stories.ts";

const at = (file, title, ...tagged) => ({ file, title, tagged });
const symbols = (...files) => findTreeFaults(files, NAMES).map((one) => one.symbol);

describe("the tree of the story titles", () => {
  it("passes a title in each branch of the tree", () => {
    assert.deepEqual(
      symbols(
        at(COMPONENT, "Components/Common/Controls/Key cap"),
        at(SHELL, "Components/Desktop/Workspace/Pane"),
        at("libs/ui/mobile/src/Shed.stories.ts", "Components/Phone/Rows/Value row"),
        at(DESKTOP, "Screens/Desktop/Identity/Devices"),
        at("apps/desktop/notes/ui/src/Row.stories.ts", "Components/Desktop/Settings/Setting row"),
        at("apps/mobile/notes/ui/src/Shed.stories.ts", "Screens/Phone/Home/Search"),
        at(PLUGIN, "Plugins/Garden Shed/Tool rack"),
        at(PLUGIN_SHOTS, "Screenshots/Desktop/Manual/Tool rack", "Rakes"),
        at(PLUGIN_BOOK, "Components/Common/Controls/Key order"),
        at("tools/plugin-stories/src/screenshots/Shed.shots.stories.ts", "Screenshots/Desktop/Plugins/Tool rack", "Rakes"),
        at(PHONE_SHOTS, "Screenshots/Phone/Google Play/Home"),
      ),
      [],
    );
  });

  it("passes a component that takes the name of its group", () => {
    assert.deepEqual(symbols(at(SHELL, "Components/Desktop/Palette")), []);
  });

  for (const [what, file, title, said] of [
    ["another root", COMPONENT, "Controls/Button", "Controls/Button has the root Controls, which is none of Components, Screens, Plugins, Screenshots"],
    ["another second level", COMPONENT, "Components/Tablet/Controls/Button", "Components/Tablet/Controls/Button has the second level Tablet, which is none of Common, Desktop, Phone"],
    ["a root alone", COMPONENT, "Components", "Components has the second level undefined, which is none of Common, Desktop, Phone"],
    ["another group", COMPONENT, "Components/Common/Buttons/Button", "Components/Common/Buttons/Button has the group Buttons, which is none of Controls, Feedback, Overlays, Content"],
    ["no group", DESKTOP, "Screens/Desktop", "Screens/Desktop has the group undefined, which is none of Settings, Identity, Connections, Workspace"],
    ["a level too many", COMPONENT, "Components/Common/Controls/Button/Icon", "Components/Common/Controls/Button/Icon is not Components/Common/<group>/<name>"],
    ["an empty level", COMPONENT, "Components/Common//Button", "Components/Common//Button has an empty level or a space beside a slash"],
    ["a picture without a name", PLUGIN_SHOTS, "Screenshots/Desktop/Manual", "Screenshots/Desktop/Manual is not Screenshots/Desktop/<group>/<name>"],
    ["a plugin without a name", PLUGIN, "Plugins/Garden Shed", "Plugins/Garden Shed is not Plugins/<plugin>/<name>"],
    ["the name of another plugin", PLUGIN, "Plugins/Garden shed/Rack", "Plugins/Garden shed/Rack names the plugin Garden shed, and its manifest.json names it Garden Shed"],
    [
      "a root of another folder",
      COMPONENT,
      "Components/Phone/Rows/Value row",
      "Components/Phone/Rows/Value row is under none of Components/Common, Screenshots/Desktop, Screenshots/Phone, the places of its folder",
    ],
    [
      "a phone picture under Desktop",
      PHONE_SHOTS,
      "Screenshots/Desktop/Video/Tour",
      "Screenshots/Desktop/Video/Tour is under none of Screens/Phone, Screenshots/Phone, the places of its folder",
    ],
    [
      "another group in the Storybook of the plugins",
      PLUGIN_BOOK,
      "Components/Common/Content/Shed",
      "Components/Common/Content/Shed is under none of Components/Common/Controls, the places of its folder",
    ],
    ["a folder without a place", "libs/plugin/manager/src/Shed.stories.ts", "Screens/Desktop/Settings/Shed", "Screens/Desktop/Settings/Shed is in a folder the tree has no place for"],
  ]) {
    it(`fails ${what}`, () => {
      assert.deepEqual(symbols(at(file, title)), [said]);
    });
  }

  it("fails a file without a literal title", () => {
    assert.deepEqual(symbols(at(COMPONENT, undefined)), ["has no literal title in its meta"]);
  });

  it("fails two titles that give the same ids, in two Storybooks", () => {
    assert.deepEqual(symbols(at(SHELL, "Components/Desktop/Settings/Path field"), at(DESKTOP, "Components/Desktop/Settings/Path Field")), [
      `Components/Desktop/Settings/Path Field is the title of ${SHELL} too`,
    ]);
  });

  it("fails a title that is a group of another title", () => {
    assert.deepEqual(symbols(at(SHELL, "Components/Desktop/Palette"), at("libs/ui/workbench/src/Many.stories.ts", "Components/Desktop/Palette/Many")), [
      "Components/Desktop/Palette is a story file and the group of Components/Desktop/Palette/Many",
    ]);
  });
});

describe("the files of the pictures", () => {
  it("fails a Screenshots title in another file and another title in a shots file", () => {
    assert.deepEqual(symbols(at(PLUGIN, "Screenshots/Desktop/Manual/Rack"), at(PLUGIN_SHOTS, "Plugins/Garden Shed/Rack")), [
      "Screenshots/Desktop/Manual/Rack is under Screenshots, and its file is no *.shots.stories.ts",
      "Plugins/Garden Shed/Rack is not under Screenshots, and its file is a *.shots.stories.ts",
    ]);
  });

  it("fails a story tagged screenshot in another file", () => {
    assert.deepEqual(symbols(at(PLUGIN, "Plugins/Garden Shed/Rack", "Rakes")), ["Rakes is tagged screenshot outside a *.shots.stories.ts"]);
  });

  it("reads the title and the tagged stories of a source, by their own tags or those of the meta", () => {
    const source = (metaTags) => `const meta: Meta = { title: 'Plugins/Garden Shed/Rack', ${metaTags} }
export default meta
export const Rakes: Story = { tags: ['screenshot'] }
export const Hoes: Story = { tags: ['behavior'] }`;
    assert.deepEqual(readStoryTitle(PLUGIN, source("")), at(PLUGIN, "Plugins/Garden Shed/Rack", "Rakes"));
    assert.deepEqual(readStoryTitle(PLUGIN, source("tags: ['screenshot']")).tagged, ["Rakes", "Hoes"]);
  });
});

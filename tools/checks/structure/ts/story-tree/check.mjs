import fs from "node:fs";
import path from "node:path";
import { getTags, readStoryFile } from "../../../../ci-stories/source.mjs";
import { listStoryFiles } from "../../../../ci-stories/stories.mjs";
import { TAG } from "../../../../shoot/shots.mjs";
import { REPO_ROOT, failOnFindings, requireMatches } from "../../../lib/graph.mjs";

const SHOTS = "Screenshots";
const SHOTS_FILE = ".shots.stories.ts";

/** The tree of the titles: each root with its second level and the groups under it. The plugins are named by their manifests. */
const TREE = {
  Components: {
    Common: ["Controls", "Feedback", "Overlays", "Content"],
    Desktop: ["Workspace", "Palette", "Welcome page", "Settings"],
    Phone: ["Bar", "Rows", "Sheets", "Messages", "Feedback", "Pages"],
  },
  Screens: {
    Desktop: ["Settings", "Identity", "Connections", "Workspace"],
    Phone: ["Home", "Chats", "Vaults", "Settings", "Subscription"],
  },
  Plugins: null,
  [SHOTS]: {
    Desktop: ["Manual", "Landing", "Plugins", "Video"],
    Phone: ["Google Play", "Video"],
  },
};

/** The branches of the tree the stories of a folder go to; the first folder that holds the file decides. */
const BRANCHES = [
  { folder: "libs/ui/components/", branches: ["Components/Common", "Screenshots/Desktop", "Screenshots/Phone"] },
  { folder: "libs/ui/workbench/", branches: ["Components/Desktop", "Screenshots/Desktop"] },
  { folder: "libs/ui/mobile/", branches: ["Components/Phone", "Screenshots/Phone"] },
  { folder: "apps/desktop/", branches: ["Screens/Desktop", "Components/Desktop/Settings", "Screenshots/Desktop"] },
  { folder: "apps/mobile/", branches: ["Screens/Phone", "Screenshots/Phone"] },
  { folder: "plugins/", branches: ["Plugins", "Screenshots/Desktop", "Screenshots/Phone"] },
  { folder: "tools/plugin-stories/src/screenshots/", branches: ["Screenshots/Desktop/Plugins"] },
  { folder: "tools/plugin-stories/", branches: ["Components/Common/Controls"] },
];

const isBelow = (title, branch) => title.startsWith(`${branch}/`);

/** The fault of a title against the tree, whatever its file; undefined when it has a place there. */
function getPlaceFault(title) {
  const levels = title.split("/");
  const [root, second, group] = levels;
  if (levels.some((one) => one === "" || one !== one.trim())) return "has an empty level or a space beside a slash";
  if (!Object.hasOwn(TREE, root)) return `has the root ${root}, which is none of ${Object.keys(TREE).join(", ")}`;
  if (root === "Plugins") return levels.length === 3 ? undefined : "is not Plugins/<plugin>/<name>";
  if (second === undefined || !Object.hasOwn(TREE[root], second)) {
    return `has the second level ${second}, which is none of ${Object.keys(TREE[root]).join(", ")}`;
  }
  const groups = TREE[root][second];
  if (!groups.includes(group)) return `has the group ${group}, which is none of ${groups.join(", ")}`;
  const isGroupLeftOut = levels.length === 3 && root !== SHOTS;
  return levels.length === 4 || isGroupLeftOut ? undefined : `is not ${root}/${second}/<group>/<name>`;
}

/** The fault of a title against the folder of its file. */
function getFolderFault(title, file, pluginNames) {
  const branches = BRANCHES.find(({ folder }) => file.startsWith(folder))?.branches;
  if (!branches) return "is in a folder the tree has no place for";
  if (!branches.some((branch) => isBelow(title, branch))) return `is under none of ${branches.join(", ")}, the places of its folder`;
  const [root, plugin] = title.split("/");
  if (root !== "Plugins") return undefined;
  const name = pluginNames.get(file.split("/")[1]);
  return plugin === name ? undefined : `names the plugin ${plugin}, and its manifest.json names it ${name}`;
}

/** The faults of the kind of file: pictures are in `*.shots.stories.ts` files and nothing else is. */
function listShotFaults({ title, file, tagged }) {
  const isShotsFile = file.endsWith(SHOTS_FILE);
  const faults = [];
  if (isShotsFile && !isBelow(title, SHOTS)) faults.push(`${title} is not under ${SHOTS}, and its file is a *${SHOTS_FILE}`);
  if (!isShotsFile && isBelow(title, SHOTS)) faults.push(`${title} is under ${SHOTS}, and its file is no *${SHOTS_FILE}`);
  if (!isShotsFile) faults.push(...tagged.map((name) => `${name} is tagged ${TAG} outside a *${SHOTS_FILE}`));
  return faults;
}

/** What Storybook compares: two titles that differ in case or punctuation give the same ids. */
const getKey = (title) => title.toLowerCase().replace(/[^a-z0-9]+/g, "-");

function listSharedTitles(files) {
  const first = new Map();
  const findings = [];
  for (const { file, title } of files) {
    const before = first.get(getKey(title));
    if (before) findings.push({ file, line: 1, symbol: `${title} is the title of ${before} too` });
    else first.set(getKey(title), file);
  }
  return findings;
}

/** A title without a group, such as Components/Desktop/Palette, takes the name of a group that holds nothing else. */
function listCrowdedGroups(files) {
  return files.flatMap(({ file, title }) => {
    const other = files.find((one) => isBelow(one.title, title));
    return other ? [{ file, line: 1, symbol: `${title} is a story file and the group of ${other.title}` }] : [];
  });
}

/**
 * The faults of the story titles against the tree.
 *
 * @param {Array<{ file: string, title?: string, tagged: string[] }>} files The story files, each with its title and the
 *   names of its stories tagged `screenshot`
 * @param {Map<string, string>} pluginNames The `name` of the manifest of each plugin, by folder
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findTreeFaults(files, pluginNames) {
  const titled = files.filter((one) => one.title !== undefined);
  const untitled = files.filter((one) => one.title === undefined).map(({ file }) => ({ file, line: 1, symbol: "has no literal title in its meta" }));
  const own = titled.flatMap((one) => {
    const placeFault = getPlaceFault(one.title) ?? getFolderFault(one.title, one.file, pluginNames);
    return [...(placeFault ? [`${one.title} ${placeFault}`] : []), ...listShotFaults(one)].map((symbol) => ({ file: one.file, line: 1, symbol }));
  });
  return [...untitled, ...own, ...listSharedTitles(titled), ...listCrowdedGroups(titled)];
}

/** The title of a story source and the names of its stories tagged `screenshot`, by their own tags or those of the meta. */
export function readStoryTitle(file, text) {
  const { title, meta, stories } = readStoryFile(file, text);
  const isTagged = (object) => getTags(object).includes(TAG);
  return { file, title, tagged: stories.filter(({ object }) => isTagged(meta) || isTagged(object)).map(({ name }) => name) };
}

function readPluginNames(files) {
  const folders = new Set(files.filter((file) => file.startsWith("plugins/")).map((file) => file.split("/")[1]));
  return new Map([...folders].map((folder) => [folder, JSON.parse(fs.readFileSync(path.join(REPO_ROOT, "plugins", folder, "manifest.json"), "utf8")).name]));
}

export async function verifyStoryTree() {
  const files = (await listStoryFiles(REPO_ROOT)).map((one) => path.relative(REPO_ROOT, one.path).split(path.sep).join("/")).sort();
  requireMatches("Story files", files.length);
  const read = files.map((file) => readStoryTitle(file, fs.readFileSync(path.join(REPO_ROOT, file), "utf8")));
  failOnFindings("A story file is outside the tree of the Storybooks", findTreeFaults(read, readPluginNames(files)));
}

export const STORY_TREE_VERIFIERS = [
  {
    id: "story-titles-follow-the-tree",
    scope: "libs",
    module: "story-tree",
    name: "Every Story Title Has a Place in the One Tree of All Storybooks, Fits Its Folder and Is Unique, and Pictures Are in *.shots.stories.ts Files",
    run: verifyStoryTree,
  },
];

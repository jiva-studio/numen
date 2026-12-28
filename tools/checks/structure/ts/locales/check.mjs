import fs from "node:fs";
import path from "node:path";
import { IntlMessageFormat } from "intl-messageformat";
import { listManifestTextKeys } from "../../../../../libs/core/client/src/manifestTextKeys.ts";
import { addSharingEntries } from "../../../../shared/manifests.mjs";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";

const LOCALE_FILE = /(^|\/)locales\/[^/]+\.json$/;

const MANIFEST_KEY = "manifest.";

/** The type of a plain text in the syntax tree of a message. */
const LITERAL = 0;

function listParameters(elements) {
  return elements.flatMap((one) => [
    ...(one.type === LITERAL || one.value === undefined ? [] : [one.value]),
    ...Object.values(one.options ?? {}).flatMap((option) => listParameters(option.value)),
    ...listParameters(one.children ?? []),
  ]);
}

/** The parameters of a text, or undefined when it is not valid ICU. */
function readParameters(text) {
  try {
    return [...new Set(listParameters(new IntlMessageFormat(text, "en").getAst()))].sort().join(", ");
  } catch {
    return undefined;
  }
}

/** The core has no manifest.json: the `manifest.` keys of its locales folder name the texts of its settings. */
const CORE_LOCALES = "libs/core/kernel/internal/adapterlib/locales";
const CORE_SETTINGS = "libs/core/kernel/adapter/settings/app.json";

function getManifestFile(file) {
  const folder = path.posix.dirname(file);
  return folder === CORE_LOCALES ? CORE_SETTINGS : path.posix.join(path.posix.dirname(folder), "manifest.json");
}

const getSharingFile = (manifestFile) => path.posix.join(path.posix.dirname(manifestFile), "sharing.json");

/** The manifest of the locales folder of `file` with the entries a build with folder sharing adds to it. */
function getManifest(documents, file) {
  const manifestFile = getManifestFile(file);
  const manifest = documents.get(manifestFile) ?? {};
  const sharing = documents.get(getSharingFile(manifestFile));
  return sharing === undefined ? manifest : addSharingEntries(manifest, sharing);
}

/**
 * The texts of the locales folders among `files` that are not valid ICU or differ from the `en.json` beside them in keys
 * or parameters. A `manifest.` key is judged against the `manifest.json` and the `sharing.json` beside the folder, for the
 * core against its settings.
 */
export function findLocaleFaults(files) {
  const documents = new Map(files.map(({ file, text }) => [file, JSON.parse(text)]));
  const findings = [];
  for (const [file, texts] of documents) {
    if (!LOCALE_FILE.test(file)) continue;
    const english = documents.get(path.posix.join(path.posix.dirname(file), "en.json")) ?? {};
    const manifestKeys = new Set(listManifestTextKeys(getManifest(documents, file)));
    const translated = Object.keys(texts).filter((key) => key.startsWith(MANIFEST_KEY));
    const required = translated.length === 0 ? [] : [...manifestKeys].filter((key) => key !== "manifest.name");
    for (const key of new Set([...Object.keys(english), ...required, ...Object.keys(texts)])) {
      const addFinding = (fault) => findings.push({ file, line: 1, symbol: `${key} ${fault}` });
      if (!(key in texts)) addFinding("is missing");
      else if (manifestKeys.has(key)) continue;
      else if (key.startsWith(MANIFEST_KEY)) addFinding(`names no text of ${path.posix.basename(getManifestFile(file))}`);
      else if (!(key in english)) addFinding("is not in en.json");
      else if (readParameters(texts[key]) === undefined) addFinding("is not valid ICU");
      else if (readParameters(texts[key]) !== readParameters(english[key])) addFinding("has other parameters than in en.json");
    }
  }
  return findings;
}

export function verifyLocalesMatchEnglish() {
  const tracked = listTrackedFiles();
  const locales = tracked.filter((file) => LOCALE_FILE.test(file));
  const manifests = new Set(locales.map(getManifestFile).flatMap((file) => [file, getSharingFile(file)]));
  const files = [...locales, ...tracked.filter((file) => manifests.has(file))].map((file) => ({
    file,
    text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8"),
  }));
  requireMatches("Files of locales folders", locales.length);
  failOnFindings("A text of a locales folder is not valid ICU or differs from English or the manifest", findLocaleFaults(files));
}

export const LOCALE_VERIFIERS = [
  {
    id: "locales-match-english",
    scope: "plugins",
    module: "locales",
    name: "Every Text of a locales Folder Is Valid ICU and Has the Keys and Parameters of English",
    run: verifyLocalesMatchEnglish,
  },
];

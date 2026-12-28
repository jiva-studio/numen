import fs from "node:fs";
import path from "node:path";
import { IntlMessageFormat } from "intl-messageformat";
import { addSharingEntries } from "../../../../shared/manifests.mjs";
import { listTextFields } from "../../../../shared/manifestTexts.mjs";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";

const LOCALE_FILE = /(^|\/)locales\/[^/]+\.json$/;

const PLUGIN_FILE = /^plugins\/[^/]+\/(manifest|sharing)\.json$/;

/** The longest description of a setting in English, in characters: one line of the settings page. */
const MAX_SETTING_DESCRIPTION_LENGTH = 64;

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

/** The core has no manifest.json: its locales folder holds the texts of its settings. */
const CORE_LOCALES = "libs/core/kernel/internal/adapterlib/locales";
const CORE_SETTINGS = "libs/core/kernel/adapter/settings/app.json";

const getEnglishFile = (manifestFile) =>
  manifestFile === CORE_SETTINGS ? `${CORE_LOCALES}/en.json` : path.posix.join(path.posix.dirname(manifestFile), "locales/en.json");

const isManifest = (file) => file === CORE_SETTINGS || path.posix.basename(file) === "manifest.json";

/** The texts of a manifest, and of the entries a build with folder sharing adds to it, that name no key of `en.json`. */
function findManifestFaults(documents, file) {
  const sharing = documents.get(path.posix.join(path.posix.dirname(file), "sharing.json"));
  const manifest = sharing === undefined ? documents.get(file) : addSharingEntries(documents.get(file), sharing);
  const english = documents.get(getEnglishFile(file)) ?? {};
  const keys = new Set(listTextFields(manifest).map(({ owner, field }) => owner[field]));
  const addFinding = (symbol) => ({ file, line: 1, symbol });
  return [
    ...[...keys].filter((key) => !Object.hasOwn(english, key)).map((key) => addFinding(`"${key}" is not a key of ${getEnglishFile(file)}`)),
    ...(manifest.settings ?? [])
      .filter((one) => [...(english[one.description] ?? "")].length > MAX_SETTING_DESCRIPTION_LENGTH)
      .map((one) => addFinding(`the description of the setting ${one.key} is longer than ${MAX_SETTING_DESCRIPTION_LENGTH} characters`)),
  ];
}

function findTextFaults(documents, file) {
  const texts = documents.get(file);
  const english = documents.get(path.posix.join(path.posix.dirname(file), "en.json")) ?? {};
  const findings = [];
  for (const key of new Set([...Object.keys(english), ...Object.keys(texts)])) {
    const addFinding = (fault) => findings.push({ file, line: 1, symbol: `${key} ${fault}` });
    if (!(key in texts)) addFinding("is missing");
    else if (!(key in english)) addFinding("is not in en.json");
    else if (readParameters(texts[key]) === undefined) addFinding("is not valid ICU");
    else if (readParameters(texts[key]) !== readParameters(english[key])) addFinding("has other parameters than in en.json");
  }
  return findings;
}

/**
 * The texts of the locales folders among `files` that are not valid ICU or differ from the `en.json` beside them in keys
 * or parameters, and the texts of the manifests and of the settings of the core that name no key of their `en.json`.
 */
export function findLocaleFaults(files) {
  const documents = new Map(files.map(({ file, text }) => [file, JSON.parse(text)]));
  return [...documents.keys()].flatMap((file) => {
    if (LOCALE_FILE.test(file)) return findTextFaults(documents, file);
    return isManifest(file) ? findManifestFaults(documents, file) : [];
  });
}

export function verifyLocalesMatchEnglish() {
  const tracked = listTrackedFiles();
  const locales = tracked.filter((file) => LOCALE_FILE.test(file));
  const manifests = tracked.filter((file) => file === CORE_SETTINGS || PLUGIN_FILE.test(file));
  const files = [...locales, ...manifests].map((file) => ({
    file,
    text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8"),
  }));
  requireMatches("Files of locales folders", locales.length);
  requireMatches("Manifests of plugins", manifests.length);
  failOnFindings("A text of a locales folder is not valid ICU or differs from English, or a manifest holds a text that is not a key", findLocaleFaults(files));
}

export const LOCALE_VERIFIERS = [
  {
    id: "locales-match-english",
    scope: "plugins",
    module: "locales",
    name: "Every Text of a Manifest Is a Key of en.json, and Every Language Is Valid ICU with the Keys and Parameters of English",
    run: verifyLocalesMatchEnglish,
  },
];

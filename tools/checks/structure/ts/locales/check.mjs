import fs from "node:fs";
import path from "node:path";
import { IntlMessageFormat } from "intl-messageformat";
import { listManifestTextKeys } from "../../../../../libs/core/client/src/manifestTextKeys.ts";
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

const getManifestFile = (file) => path.posix.join(path.posix.dirname(path.posix.dirname(file)), "manifest.json");

/**
 * The texts of the locales folders among `files` that are not valid ICU or differ from the `en.json` beside them in keys
 * or parameters. A `manifest.` key is judged against the `manifest.json` beside the folder.
 */
export function findLocaleFaults(files) {
  const documents = new Map(files.map(({ file, text }) => [file, JSON.parse(text)]));
  const findings = [];
  for (const [file, texts] of documents) {
    if (!LOCALE_FILE.test(file)) continue;
    const english = documents.get(path.posix.join(path.posix.dirname(file), "en.json")) ?? {};
    const manifestKeys = new Set(listManifestTextKeys(documents.get(getManifestFile(file)) ?? {}));
    const translated = Object.keys(texts).filter((key) => key.startsWith(MANIFEST_KEY));
    const required = translated.length === 0 ? [] : [...manifestKeys].filter((key) => key !== "manifest.name");
    for (const key of new Set([...Object.keys(english), ...required, ...Object.keys(texts)])) {
      const addFinding = (fault) => findings.push({ file, line: 1, symbol: `${key} ${fault}` });
      if (!(key in texts)) addFinding("is missing");
      else if (manifestKeys.has(key)) continue;
      else if (key.startsWith(MANIFEST_KEY)) addFinding("names no text of manifest.json");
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
  const manifests = new Set(locales.map(getManifestFile));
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

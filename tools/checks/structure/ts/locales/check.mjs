import fs from "node:fs";
import path from "node:path";
import { IntlMessageFormat } from "intl-messageformat";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";

const LOCALE_FILE = /(^|\/)locales\/[^/]+\.json$/;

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

/** The texts that are not valid ICU or differ from the `en.json` beside them in keys or parameters. */
export function findLocaleFaults(files) {
  const locales = new Map(files.map(({ file, text }) => [file, JSON.parse(text)]));
  const findings = [];
  for (const [file, texts] of locales) {
    const english = locales.get(path.posix.join(path.posix.dirname(file), "en.json")) ?? {};
    for (const key of Object.keys({ ...english, ...texts })) {
      if (key.startsWith("manifest.")) continue;
      const addFinding = (fault) => findings.push({ file, line: 1, symbol: `${key} ${fault}` });
      if (!(key in texts)) addFinding("is missing");
      else if (!(key in english)) addFinding("is not in en.json");
      else if (readParameters(texts[key]) === undefined) addFinding("is not valid ICU");
      else if (readParameters(texts[key]) !== readParameters(english[key])) addFinding("has other parameters than in en.json");
    }
  }
  return findings;
}

export function verifyLocalesMatchEnglish() {
  const files = listTrackedFiles()
    .filter((file) => LOCALE_FILE.test(file))
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8") }));
  requireMatches("Files of locales folders", files.length);
  failOnFindings("A text of a locales folder is not valid ICU or differs from English", findLocaleFaults(files));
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

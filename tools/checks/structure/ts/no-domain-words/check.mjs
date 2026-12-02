import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";

/** The words of a plugin domain that the core, its protocol and the shared SDK must not name (§11 (l)). */
export const DOMAIN_WORDS = ["model", "engine", "agent"];

const KERNEL = "libs/core/kernel/";
const PROTOCOL_PROTO = "libs/shared/protocol/proto/";
const SDK_TS = "libs/plugin/sdk-ts/src/";
const SDK_TS_CONTRACTS = "libs/plugin/sdk-ts/src/contracts/";
const SDK_GO = "libs/plugin/sdk-go/";
const SDK_GO_CONTRACTS = "libs/plugin/sdk-go/contracts/";
const CORE_SETTINGS = "libs/core/kernel/adapter/settings/app.json";
const PLUGIN_MANIFEST = /^plugins\/([a-z][a-z0-9-]*)\/manifest\.json$/;
const ALLOWED_FILE = path.join(path.dirname(fileURLToPath(import.meta.url)), "allowed.json");

const isWithin = (file, root) => file.startsWith(root);
const isGenerated = (text) => /^[ \t]*(\/\/|#|\/\*)\s*(Code generated .* DO NOT EDIT|@generated)/m.test(text.split("\n").slice(0, 20).join("\n"));

/** The lowercase words of a name: `ModelProvider`, `ERROR_CODE_NO_MODEL`, `plex-board` and `a.b` split at each boundary. */
export function splitWords(name) {
  return name
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2")
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .map((word) => word.toLowerCase());
}

/**
 * The vocabulary derived from the folders of `plugins/`: the domain words, the plugin ids of two words or more as word
 * sequences, and the second word that two plugin ids of three words or more share when no id starts with it (`plex` of the
 * `views-plex-*` plugins). An id of one word (`notes`) is a word of the core and is left out.
 */
export function deriveVocabulary(files, words = DOMAIN_WORDS) {
  const ids = files.map((file) => PLUGIN_MANIFEST.exec(file)?.[1]).filter(Boolean).map(splitWords);
  const leading = new Set(ids.map((id) => id[0]));
  const counts = new Map();
  for (const id of ids) if (id.length > 2) counts.set(id[1], (counts.get(id[1]) ?? 0) + 1);
  const shared = [...counts].filter(([word, count]) => count > 1 && !leading.has(word)).map(([word]) => word);
  return { words: [...words, ...shared], sequences: ids.filter((id) => id.length > 1), pluginCount: ids.length };
}

/** The domain words and plugin ids that a name holds, as `word` or `plugin-id`. */
export function findDomainWords(name, vocabulary) {
  const parts = splitWords(name);
  const found = vocabulary.words.filter((word) => parts.some((part) => part === word || part === word + "s"));
  for (const sequence of vocabulary.sequences) {
    for (let at = 0; at + sequence.length <= parts.length; at++) {
      if (sequence.every((word, index) => parts[at + index] === word)) found.push(sequence.join("-"));
    }
  }
  return found;
}

/** The text of a Go or proto source with comments, strings and runes replaced by spaces, newlines kept. */
function blankNoise(text, { raw, rune }) {
  let out = "";
  for (let at = 0; at < text.length; ) {
    const here = text[at];
    const next = text[at + 1];
    let end = at + 1;
    if (here === "/" && next === "/") end = text.indexOf("\n", at) < 0 ? text.length : text.indexOf("\n", at);
    else if (here === "/" && next === "*") end = text.indexOf("*/", at + 2) < 0 ? text.length : text.indexOf("*/", at + 2) + 2;
    else if (here === '"' || (rune && here === "'") || (raw && here === "`")) {
      for (; end < text.length && text[end] !== here && (here === "`" || text[end] !== "\n"); end++) if (text[end] === "\\" && here !== "`") end++;
      end = Math.min(end + 1, text.length);
    } else {
      out += here;
      at++;
      continue;
    }
    out += text.slice(at, end).replace(/[^\n]/g, " ");
    at = end;
  }
  return out;
}

function readIdentifiers(text, options) {
  const found = [];
  blankNoise(text, options).split("\n").forEach((line, index) => {
    for (const [name] of line.matchAll(/[A-Za-z_][A-Za-z0-9_]*/g)) found.push({ line: index + 1, name });
  });
  return found;
}

/** The identifiers of a Go source outside comments and strings; `exportedOnly` keeps the capitalized ones. */
export function readGoNames(text, exportedOnly = false) {
  return readIdentifiers(text, { raw: true, rune: true }).filter(({ name }) => !exportedOnly || /^[A-Z]/.test(name));
}

/** The identifiers of a proto file outside comments and strings: messages, services, RPCs, fields and enum values. */
export function readProtoNames(text) {
  return readIdentifiers(text, { raw: false, rune: false });
}

/** The names a TypeScript module exports: declarations, variables and export specifiers. */
export function readTsExportedNames(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const found = [];
  const add = (node) => found.push({ line: source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1, name: node.text });
  const addBinding = (node) => {
    if (ts.isIdentifier(node)) add(node);
    else if (!ts.isOmittedExpression(node)) node.elements?.forEach((element) => addBinding(element.name ?? element));
  };
  for (const statement of source.statements) {
    if (ts.isExportDeclaration(statement)) {
      if (statement.exportClause && ts.isNamedExports(statement.exportClause)) statement.exportClause.elements.forEach((element) => add(element.name));
      else if (statement.exportClause) add(statement.exportClause.name);
      continue;
    }
    if (!ts.canHaveModifiers(statement) || !ts.getModifiers(statement)?.some((modifier) => modifier.kind === ts.SyntaxKind.ExportKeyword)) continue;
    if (ts.isVariableStatement(statement)) statement.declarationList.declarations.forEach((declaration) => addBinding(declaration.name));
    else if (statement.name && ts.isIdentifier(statement.name)) add(statement.name);
  }
  return found;
}

/** The keys and the texts of a JSON document, each with the path that holds it. */
export function readJsonNames(text) {
  const found = [];
  const visit = (value, at) => {
    if (typeof value === "string") found.push({ line: 1, name: value, at });
    else if (Array.isArray(value)) value.forEach((item, index) => visit(item, `${at}[${index}]`));
    else if (value && typeof value === "object") {
      for (const [key, item] of Object.entries(value)) {
        found.push({ line: 1, name: key, at: `${at}.${key}` });
        visit(item, `${at}.${key}`);
      }
    }
  };
  visit(JSON.parse(text), "");
  return found;
}

/** The names of one file that the check reads, by the kind of file; null when the file is out of scope. */
function readNames(file, text) {
  const isTest = /(_test\.go|\.(test|spec)\.[mc]?[jt]s)$/.test(file);
  if (file === CORE_SETTINGS) return readJsonNames(text);
  if (isTest || (file.endsWith(".go") || file.endsWith(".ts")) && isGenerated(text)) return null;
  if (isWithin(file, KERNEL) && file.endsWith(".go")) return readGoNames(text);
  if (isWithin(file, PROTOCOL_PROTO) && file.endsWith(".proto")) return readProtoNames(text);
  if (isWithin(file, SDK_TS) && !isWithin(file, SDK_TS_CONTRACTS) && file.endsWith(".ts")) return readTsExportedNames(file, text);
  if (isWithin(file, SDK_GO) && !isWithin(file, SDK_GO_CONTRACTS) && file.endsWith(".go")) return readGoNames(text, true);
  return null;
}

/**
 * Lists every name of the core, the core protocol, the shared SDK and the core settings file, and every file name among
 * them, that holds a domain word or a plugin id, unless `allowed` names it. `readText` reads a file by its path from the
 * root. Returns the findings, the number of files read and the number of plugins the vocabulary comes from.
 */
export function findDomainVocabulary(files, readText, allowed = []) {
  const vocabulary = deriveVocabulary(files);
  const kept = new Set(allowed.map(({ name }) => name));
  const findings = [];
  let read = 0;
  for (const file of files) {
    const text = file === CORE_SETTINGS || /\.(go|proto|ts)$/.test(file) ? readText(file) : null;
    const names = text === null ? null : readNames(file, text);
    if (!names) continue;
    read++;
    const stem = path.posix.basename(file).replace(/\..*$/, "");
    for (const { line, name, at } of [{ line: 1, name: stem, at: "file name" }, ...names]) {
      if (kept.has(name)) continue;
      for (const word of findDomainWords(name, vocabulary)) findings.push({ file, line, symbol: `${at ? at + " " : ""}${name} holds the domain word ${word}` });
    }
  }
  return { findings, read, pluginCount: vocabulary.pluginCount };
}

/** The allowed names of `allowed.json`; each names itself and a reason. */
export function readAllowed(text) {
  const { allowed } = JSON.parse(text);
  for (const item of allowed) {
    if (!item.name || !item.reason) throw new Error(`allowed.json: an entry needs a name and a reason: ${JSON.stringify(item)}`);
  }
  return allowed;
}

/** No name of the core, the core protocol or the shared SDK holds a plugin domain word or a plugin id. */
export function verifyNoDomainWordsInCore() {
  const { findings, read, pluginCount } = findDomainVocabulary(
    listTrackedFiles(),
    (file) => fs.readFileSync(path.join(REPO_ROOT, file), "utf8"),
    readAllowed(fs.readFileSync(ALLOWED_FILE, "utf8")),
  );
  requireMatches("plugins of the repository", pluginCount);
  requireMatches("files of the core, the protocol, the shared SDK and the core settings", read);
  failOnFindings("The core, the protocol or the shared SDK names a plugin domain", findings);
}

export const NO_DOMAIN_WORDS_VERIFIERS = [
  {
    id: "no-domain-words-in-core",
    scope: "libs",
    module: "no-domain-words",
    name: "No Domain Words In Core (no name of libs/core/kernel, libs/shared/protocol, the shared SDKs outside their contracts or the core settings holds model, engine, agent or a plugin id)",
    run: verifyNoDomainWordsInCore,
  },
];

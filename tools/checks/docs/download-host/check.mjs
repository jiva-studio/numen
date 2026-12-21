import fs from "node:fs";
import path from "node:path";
import { fromMarkdown } from "mdast-util-from-markdown";
import ts from "typescript";
import { parse as parseShell } from "unbash";
import { LineCounter, parseAllDocuments, visit as visitYaml } from "yaml";
import { REPO_ROOT, failOnFindings, listTrackedFiles, readSourceText, requireMatches } from "../../lib/graph.mjs";
import { listNodes } from "../../lib/shell.mjs";

const GITHUB_HOSTS = new Set(["github.com", "www.github.com"]);

/** The files whose values the check reads: JSON, YAML, Markdown, shell scripts and Go, Vue and script sources. */
export const READ_FILE = /\.(json|ya?ml|md|sh|bash|go|proto|vue|ts|tsx|mts|cts|js|mjs|cjs)$/;

/** Whether a value is the address of a file of a GitHub release of Numen: `releases/download/<tag>/...` or `releases/latest/download/...`. */
export function isReleaseDownload(value) {
  let url;
  try {
    url = new URL(value);
  } catch {
    return false;
  }
  if (!["http:", "https:"].includes(url.protocol) || !GITHUB_HOSTS.has(url.hostname)) return false;
  const [owner, repo, releases, ...rest] = url.pathname.split("/").filter(Boolean).map((one) => one.toLowerCase());
  if (owner !== "jiva-studio" || repo !== "numen" || releases !== "releases") return false;
  return rest[0] === "download" || (rest[0] === "latest" && rest[1] === "download");
}

/** The string values of a JSON document, read from its syntax tree. */
function readJsonValues(file, text) {
  const tree = ts.parseJsonText(file, text);
  const values = [];
  const visit = (node) => {
    if (ts.isStringLiteral(node)) values.push({ line: tree.getLineAndCharacterOfPosition(node.getStart(tree)).line + 1, value: node.text });
    ts.forEachChild(node, visit);
  };
  visit(tree);
  return values;
}

/** The string scalars of the documents of a YAML file. */
function readYamlValues(text) {
  const lineCounter = new LineCounter();
  const values = [];
  for (const document of parseAllDocuments(text, { lineCounter })) {
    visitYaml(document, {
      Scalar(_, node) {
        if (typeof node.value === "string") values.push({ line: lineCounter.linePos(node.range?.[0] ?? 0).line, value: node.value });
      },
    });
  }
  return values;
}

/** The addresses of the links, images and link definitions of a Markdown document. */
function readMarkdownLinks(text) {
  const values = [];
  const visit = (node) => {
    if (typeof node.url === "string") values.push({ line: node.position?.start.line ?? 1, value: node.url });
    for (const child of node.children ?? []) visit(child);
  };
  visit(fromMarkdown(text));
  return values;
}

/** The words of a shell script, with their quotes removed and their expansions as written; a word unbash reaches by two fields is read once. */
function readShellWords(text) {
  const lineOf = (offset) => text.slice(0, offset).split("\n").length;
  const words = new Map(listNodes(parseShell(text), "Word").map((word) => [word.pos, word]));
  return [...words.values()].map((word) => ({ line: lineOf(word.pos), value: word.value }));
}

/** The values a file holds, by its kind: string values of JSON and YAML, Markdown links, string literals of scripts. */
export function readValues(file, text) {
  if (/\.json$/.test(file)) return readJsonValues(file, text);
  if (/\.ya?ml$/.test(file)) return readYamlValues(text);
  if (/\.md$/.test(file)) return readMarkdownLinks(text);
  if (/\.(sh|bash)$/.test(file)) return readShellWords(text);
  return readSourceText(file, text)?.literals ?? [];
}

/**
 * The values of the files that download a build of Numen from a GitHub release.
 *
 * @param {Array<{ file: string, text: string }>} files The files, with their text
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findReleaseDownloads(files) {
  const findings = [];
  for (const { file, text } of files) {
    for (const { line, value } of readValues(file, text)) {
      if (isReleaseDownload(value)) findings.push({ file, line, symbol: `${value}: download it from dl.numen.md` });
    }
  }
  return findings;
}

export function verifyDownloadsComeFromTheDownloadHost() {
  const files = listTrackedFiles()
    .filter((file) => READ_FILE.test(file) && fs.statSync(path.join(REPO_ROOT, file), { throwIfNoEntry: false })?.isFile())
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8") }));
  requireMatches("JSON, YAML, Markdown and script files", files.length);
  failOnFindings("A file downloads a build of Numen from a GitHub release", findReleaseDownloads(files));
}

export const DOWNLOAD_HOST_VERIFIERS = [
  {
    id: "downloads-come-from-the-download-host",
    scope: "libs",
    module: "download-host",
    name: "The Builds of Numen Are Downloaded from dl.numen.md, Not from a GitHub Release",
    run: verifyDownloadsComeFromTheDownloadHost,
  },
];

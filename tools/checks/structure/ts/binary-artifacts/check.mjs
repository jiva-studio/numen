import fs from "node:fs";
import path from "node:path";
import { parse } from "unbash";
import { runTool } from "../../../../shared/tools.mjs";
import { REPO_ROOT, failOnFindings, requireMatches } from "../../../lib/graph.mjs";

/** The extensions OpenSSF Scorecard's Binary-Artifacts check counts as binaries. */
const BINARY_EXTENSIONS = new Set([
  "a", "bundle", "class", "crx", "deb", "dex", "dey", "dll", "drv", "efi", "elf", "exe", "iso", "jar",
  "lib", "macho", "msi", "o", "ocx", "par", "pyc", "pyo", "rpm", "so", "wasm", "whl",
]);

/** The leading bytes of executables and packages, whatever the file is named. */
const BINARY_MAGICS = [
  [0x7f, 0x45, 0x4c, 0x46],
  [0xfe, 0xed, 0xfa, 0xce],
  [0xfe, 0xed, 0xfa, 0xcf],
  [0xce, 0xfa, 0xed, 0xfe],
  [0xcf, 0xfa, 0xed, 0xfe],
  [0xca, 0xfe, 0xba, 0xbe],
  [0x4d, 0x5a],
  [0x00, 0x61, 0x73, 0x6d],
  [0x21, 0x3c, 0x61, 0x72, 0x63, 0x68, 0x3e, 0x0a],
  [0xed, 0xab, 0xee, 0xdb],
  [0x43, 0x72, 0x32, 0x34],
  [0x64, 0x65, 0x78, 0x0a],
];

const HEAD_BYTES = 1024;

const isText = (head) => !head.includes(0) && new TextDecoder("utf-8", { fatal: false }).decode(head).indexOf("�") < 0;
const hasMagic = (head) => BINARY_MAGICS.some((magic) => magic.every((byte, i) => head[i] === byte));

/**
 * The files that are binaries: a Scorecard binary extension or the leading bytes of an executable,
 * on content that is not text.
 *
 * @param {Array<{ file: string, head: Uint8Array }>} files
 */
export function findBinaryArtifacts(files) {
  return files
    .filter(({ file, head }) => {
      const extension = path.extname(file).slice(1).toLowerCase();
      return head.length > 0 && !isText(head) && (BINARY_EXTENSIONS.has(extension) || hasMagic(head));
    })
    .map(({ file }) => ({ file, line: 1, symbol: "a binary is committed; build or download it instead" }));
}

/** The Gradle version a gradle-wrapper.properties names in its distributionUrl. */
export function readDistributionVersion(properties) {
  const entries = new Map(
    properties
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line && !line.startsWith("#") && line.includes("="))
      .map((line) => [line.slice(0, line.indexOf("=")).trim(), line.slice(line.indexOf("=") + 1).trim().replaceAll("\\", "")]),
  );
  const url = entries.get("distributionUrl");
  if (!url) return null;
  const name = path.posix.basename(new URL(url).pathname);
  for (const type of ["-bin.zip", "-all.zip"]) {
    if (name.startsWith("gradle-") && name.endsWith(type)) return name.slice("gradle-".length, -type.length);
  }
  return null;
}

const URL_PREFIX = "https://raw.githubusercontent.com/gradle/gradle/v";
const URL_SUFFIX = "/gradle/wrapper/gradle-wrapper.jar";
const SHA256 = /^[0-9a-f]{64}$/;

/** The fields of a node of unbash, with those it parses on first read (getters of its class). */
function readFields(node) {
  const fields = new Set(Object.keys(node));
  for (let proto = Object.getPrototypeOf(node); proto && proto !== Object.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const [key, descriptor] of Object.entries(Object.getOwnPropertyDescriptors(proto))) if (descriptor.get) fields.add(key);
  }
  fields.delete("errors");
  return fields;
}

/** Calls visit on every node of a syntax tree of unbash, depth first. */
function visitNodes(node, visit) {
  if (Array.isArray(node)) {
    for (const one of node) visitNodes(one, visit);
    return;
  }
  if (!node || typeof node !== "object") return;
  if (typeof node.type === "string") visit(node);
  for (const field of readFields(node)) visitNodes(node[field], visit);
}

const listNodes = (node, type) => {
  const found = [];
  visitNodes(node, (one) => one.type === type && found.push(one));
  return found;
};

/**
 * The value of a word with the variables of a single literal assignment put in; any other
 * expansion stays as it is written.
 */
function resolveWord(word, assignments, seen = new Set()) {
  if (!word?.parts) return word?.value ?? "";
  return word.parts
    .map((part) => {
      if (part.type === "Literal") return part.value;
      if (part.type === "DoubleQuoted") return resolveWord(part, assignments, seen);
      if (part.type === "SimpleExpansion") {
        const name = part.text.slice(1);
        const values = assignments.get(name) ?? [];
        if (values.length !== 1 || seen.has(name) || values[0].parts?.some((one) => one.type === "CommandExpansion")) return part.text;
        return resolveWord(values[0], assignments, new Set([...seen, name]));
      }
      return part.text;
    })
    .join("");
}

/** The variables a word expands. */
const listExpandedNames = (word) =>
  [...listNodes(word, "SimpleExpansion").map((one) => one.text.slice(1)), ...listNodes(word, "ParameterExpansion").map((one) => one.parameter)];

/** The arguments of a command, redirects left out. */
const listArguments = (command) => (command.suffix ?? []).filter((one) => one.type === "Word");

const getName = (command) => command.name?.value;

/** The word after an option, resolved. */
function readOption(command, option, assignments) {
  const words = listArguments(command);
  const at = words.findIndex((one) => one.value === option);
  return at >= 0 && at + 1 < words.length ? resolveWord(words[at + 1], assignments) : null;
}

/**
 * What a gradlew misses of the download of gradle-wrapper.jar, read from its syntax tree: a curl of
 * the jar of the version, a SHA-256 of what it wrote, a test that stops on a digest other than a
 * pinned one, a move to the jar that Java runs, all before the exec.
 */
export function findDownloadGaps(gradlew, version) {
  const tree = parse(gradlew);
  if (tree.errors?.length) return [`gradlew does not parse: ${tree.errors[0].message}`];
  const assignments = new Map();
  for (const one of listNodes(tree, "Assignment")) assignments.set(one.name, [...(assignments.get(one.name) ?? []), one.value]);
  const statements = tree.commands.map((statement) => ({ statement, commands: listNodes(statement, "Command") }));
  const commands = statements.flatMap(({ commands: all }, index) => all.map((command) => ({ command, index })));

  const jars = new Set(commands.map(({ command }) => readOption(command, "-jar", assignments)).filter(Boolean));
  const exec = commands.find(({ command }) => getName(command) === "exec");
  const downloads = commands
    .filter(({ command }) => getName(command) === "curl")
    .map(({ command, index }) => ({
      index,
      url: listArguments(command).map((word) => resolveWord(word, assignments)).find((value) => value.startsWith(URL_PREFIX) && value.endsWith(URL_SUFFIX)),
      target: readOption(command, "-o", assignments),
    }))
    .filter((one) => one.url && one.target);
  if (downloads.length === 0) return ["gradlew does not download gradle-wrapper.jar; run ./gradlew wrapper to write the download back"];

  const gaps = [];
  const [download] = downloads;
  const downloaded = download.url.slice(URL_PREFIX.length, -URL_SUFFIX.length);
  if (downloaded !== version) gaps.push(`gradlew downloads gradle-wrapper.jar of ${downloaded}, the properties name ${version}`);
  if (exec && exec.index <= download.index) gaps.push("gradlew downloads gradle-wrapper.jar after it starts Java");

  const isDigestOfDownload = (command) => {
    const values = listArguments(command).map((word) => resolveWord(word, assignments));
    if (!values.includes(download.target)) return false;
    if (getName(command) === "sha256sum") return true;
    return getName(command) === "shasum" && values[values.indexOf("-a") + 1] === "256";
  };
  const digests = new Set(
    [...assignments].filter(([, values]) => values.some((value) => listNodes(value, "Command").some(isDigestOfDownload))).map(([name]) => name),
  );
  if (digests.size === 0) gaps.push("gradlew does not compute the SHA-256 of the downloaded jar");

  const isPinned = (word) => SHA256.test(resolveWord(word, assignments));
  const isStop = (command) => ["die", "exit"].includes(getName(command));
  const checks = listNodes(tree, "If").filter((branch) =>
    listNodes(branch.clause, "Command").some((test) => {
      const words = listArguments(test);
      if (!["[", "test"].includes(getName(test)) || words.length < 3) return false;
      const at = words.findIndex((one) => one.value === "!=");
      if (at < 1 || at + 1 >= words.length) return false;
      const [left, right] = [words[at - 1], words[at + 1]];
      const isDigest = (word) => listExpandedNames(word).some((name) => digests.has(name));
      return (isDigest(left) && isPinned(right)) || (isDigest(right) && isPinned(left));
    }) && listNodes(branch.then, "Command").some(isStop),
  );
  if (digests.size > 0 && checks.length === 0) gaps.push("gradlew does not stop on a SHA-256 other than the pinned one");

  const isMoveToJar = (command) => {
    const values = listArguments(command).map((word) => resolveWord(word, assignments));
    return getName(command) === "mv" && values.length === 2 && values[0] === download.target && jars.has(values[1]);
  };
  if (!commands.some(({ command }) => isMoveToJar(command))) gaps.push("gradlew does not move the download to the jar it runs");
  return gaps;
}

/**
 * The Gradle wrappers whose gradlew does not download gradle-wrapper.jar for the version the
 * properties name, whose jar git does not ignore, or that keep a gradlew.bat, which cannot download it.
 *
 * @param {Array<{ dir: string, properties: string, gradlew: string | null, hasBatch: boolean, isJarIgnored: boolean }>} wrappers
 */
export function findWrappersWithoutDownload(wrappers) {
  const found = [];
  for (const { dir, properties, gradlew, hasBatch, isJarIgnored } of wrappers) {
    const file = `${dir}/gradlew`;
    const version = readDistributionVersion(properties);
    if (!version) {
      found.push({ file: `${dir}/gradle/wrapper/gradle-wrapper.properties`, line: 1, symbol: "no Gradle version in distributionUrl" });
      continue;
    }
    if (!isJarIgnored) found.push({ file: `${dir}/.gitignore`, line: 1, symbol: "gradle/wrapper/gradle-wrapper.jar is not ignored" });
    if (hasBatch) found.push({ file: `${dir}/gradlew.bat`, line: 1, symbol: "gradlew.bat runs a jar that is not in git; remove it" });
    if (gradlew === null) found.push({ file, line: 1, symbol: "no gradlew" });
    else for (const symbol of findDownloadGaps(gradlew, version)) found.push({ file, line: 1, symbol });
  }
  return found;
}

const listTrackedFiles = () =>
  (runTool("git", ["ls-files", "-z"], { cwd: REPO_ROOT, encoding: "utf8", maxBuffer: 1 << 28 }).stdout || "")
    .split("\0")
    .filter((file) => file && fs.existsSync(path.join(REPO_ROOT, file)) && fs.statSync(path.join(REPO_ROOT, file)).isFile());

function readHead(file) {
  const handle = fs.openSync(path.join(REPO_ROOT, file), "r");
  try {
    const head = Buffer.alloc(HEAD_BYTES);
    return head.subarray(0, fs.readSync(handle, head, 0, HEAD_BYTES, 0));
  } finally {
    fs.closeSync(handle);
  }
}

export function verifyNoBinaryArtifacts() {
  const files = listTrackedFiles();
  requireMatches("Tracked files", files.length);
  failOnFindings("Binaries committed to the repository", findBinaryArtifacts(files.map((file) => ({ file, head: readHead(file) }))));
}

export function verifyGradleWrappersDownloadTheirJar() {
  const tracked = listTrackedFiles();
  const wrappers = tracked
    .filter((file) => file.endsWith("gradle/wrapper/gradle-wrapper.properties"))
    .map((file) => {
      const dir = path.posix.dirname(path.posix.dirname(path.posix.dirname(file)));
      const gradlew = path.join(REPO_ROOT, dir, "gradlew");
      const ignored = runTool("git", ["check-ignore", "-q", "--no-index", `${dir}/gradle/wrapper/gradle-wrapper.jar`], { cwd: REPO_ROOT });
      return {
        dir,
        properties: fs.readFileSync(path.join(REPO_ROOT, file), "utf8"),
        gradlew: fs.existsSync(gradlew) ? fs.readFileSync(gradlew, "utf8") : null,
        hasBatch: tracked.includes(`${dir}/gradlew.bat`),
        isJarIgnored: ignored.status === 0,
      };
    });
  requireMatches("Gradle wrappers", wrappers.length);
  failOnFindings("Gradle wrappers that do not download their jar", findWrappersWithoutDownload(wrappers));
}

export const BINARY_ARTIFACTS_VERIFIERS = [
  {
    id: "no-binary-artifacts",
    scope: "apps",
    module: "binary-artifacts",
    name: "No Binary Is Committed (the extensions and executables OpenSSF Scorecard counts)",
    run: verifyNoBinaryArtifacts,
  },
  {
    id: "gradle-wrapper-downloads-its-jar",
    scope: "apps",
    module: "binary-artifacts",
    name: "Every gradlew Downloads gradle-wrapper.jar of Its Gradle Version and Checks Its SHA-256; Git Ignores the Jar",
    run: verifyGradleWrappersDownloadTheirJar,
  },
];

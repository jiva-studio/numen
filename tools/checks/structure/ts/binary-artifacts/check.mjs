import fs from "node:fs";
import path from "node:path";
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
const DOWNLOAD_BEGIN = "# BEGIN gradle-wrapper.jar download";
const DOWNLOAD_END = "# END gradle-wrapper.jar download";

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
  return /^distributionUrl=.*\/gradle-([^-/]+)-(?:bin|all)\.zip\s*$/m.exec(properties)?.[1] ?? null;
}

/**
 * The Gradle wrappers whose gradlew does not download gradle-wrapper.jar for the version the
 * properties name, or whose jar git does not ignore.
 *
 * @param {Array<{ dir: string, properties: string, gradlew: string | null, isJarIgnored: boolean }>} wrappers
 */
export function findWrappersWithoutDownload(wrappers) {
  const found = [];
  for (const { dir, properties, gradlew, isJarIgnored } of wrappers) {
    const file = `${dir}/gradlew`;
    const version = readDistributionVersion(properties);
    if (!version) {
      found.push({ file: `${dir}/gradle/wrapper/gradle-wrapper.properties`, line: 1, symbol: "no Gradle version in distributionUrl" });
      continue;
    }
    if (!isJarIgnored) found.push({ file: `${dir}/.gitignore`, line: 1, symbol: "gradle/wrapper/gradle-wrapper.jar is not ignored" });
    if (gradlew === null) {
      found.push({ file, line: 1, symbol: "no gradlew" });
      continue;
    }
    const begin = gradlew.indexOf(DOWNLOAD_BEGIN);
    const end = gradlew.indexOf(DOWNLOAD_END);
    if (begin < 0 || end < begin) {
      found.push({ file, line: 1, symbol: "gradlew does not download gradle-wrapper.jar; run ./gradlew wrapper to write the download back" });
      continue;
    }
    const block = gradlew.slice(begin, end);
    const line = gradlew.slice(0, begin).split("\n").length;
    const url = /^\s*WRAPPER_URL=https:\/\/raw\.githubusercontent\.com\/gradle\/gradle\/v([^/\s]+)\/gradle\/wrapper\/gradle-wrapper\.jar$/m.exec(block);
    if (url?.[1] !== version) found.push({ file, line, symbol: `gradlew downloads gradle-wrapper.jar of ${url?.[1] ?? "no version"}, the properties name ${version}` });
    if (!/^\s*WRAPPER_SHA256=[0-9a-f]{64}$/m.test(block)) found.push({ file, line, symbol: "gradlew pins no SHA-256 of gradle-wrapper.jar" });
    if (!/"\$\{WRAPPER_DIGEST%% \*\}" != "\$WRAPPER_SHA256"/.test(block)) found.push({ file, line, symbol: "gradlew does not compare the SHA-256 of the downloaded jar" });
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
  const wrappers = listTrackedFiles()
    .filter((file) => file.endsWith("gradle/wrapper/gradle-wrapper.properties"))
    .map((file) => {
      const dir = path.posix.dirname(path.posix.dirname(path.posix.dirname(file)));
      const gradlew = path.join(REPO_ROOT, dir, "gradlew");
      const ignored = runTool("git", ["check-ignore", "-q", "--no-index", `${dir}/gradle/wrapper/gradle-wrapper.jar`], { cwd: REPO_ROOT });
      return {
        dir,
        properties: fs.readFileSync(path.join(REPO_ROOT, file), "utf8"),
        gradlew: fs.existsSync(gradlew) ? fs.readFileSync(gradlew, "utf8") : null,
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

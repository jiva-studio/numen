import fs from "node:fs";
import path from "node:path";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../lib/graph.mjs";

/** A download from a GitHub release of Numen. The builds are served from dl.numen.md. */
const RELEASE_DOWNLOAD = /github\.com\/jiva-studio\/numen\/releases\/(?:latest\/)?download\//g;

/**
 * The files that may name such an address: a changelog tells what was, and the flake of the tree
 * names the build it was last pointed at until `tools/build-nix/update.sh` points it again.
 */
const ALLOWED = [/(^|\/)CHANGELOG[^/]*$/, /^tools\/build-nix\/release\.json$/];

/** Whether a tracked file is read: text the check can search, outside the allowed files. */
export function isReadFile(file) {
  return !ALLOWED.some((pattern) => pattern.test(file));
}

/**
 * The lines of the files that download from a GitHub release of Numen.
 *
 * @param {Array<{ file: string, text: string }>} files The files, with their text
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findReleaseDownloads(files) {
  const findings = [];
  for (const { file, text } of files) {
    text.split("\n").forEach((line, index) => {
      for (const match of line.matchAll(RELEASE_DOWNLOAD)) {
        findings.push({ file, line: index + 1, symbol: `${match[0]}: link to dl.numen.md/releases/ instead` });
      }
    });
  }
  return findings;
}

export function verifyDownloadsComeFromTheDownloadHost() {
  const files = listTrackedFiles()
    .filter((file) => isReadFile(file) && fs.statSync(path.join(REPO_ROOT, file)).isFile())
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file)) }))
    .filter(({ text }) => !text.includes(0))
    .map(({ file, text }) => ({ file, text: text.toString("utf8") }));
  requireMatches("Tracked text files", files.length);
  failOnFindings("A file downloads a build of Numen from a GitHub release", findReleaseDownloads(files));
}

export const DOWNLOAD_HOST_VERIFIERS = [
  {
    id: "downloads-come-from-the-download-host",
    scope: "apps",
    module: "download-host",
    name: "The Builds of Numen Are Downloaded from dl.numen.md, Not from a GitHub Release",
    run: verifyDownloadsComeFromTheDownloadHost,
  },
];

import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findReleaseDownloads, isReleaseDownload } from "./check.mjs";

const REPOSITORY = ["https://github.com", "jiva-studio", "numen"].join("/");
const DOWNLOAD = `${REPOSITORY}/${["releases", "download", "v2026.1.1", "numen-linux-amd64.tar.gz"].join("/")}`;
const LATEST = `${REPOSITORY}/${["releases", "latest", "download", "numen-linux-amd64.tar.gz"].join("/")}`;
const PAGE = `${REPOSITORY}/${["releases", "tag", "v2026.1.1"].join("/")}`;
const OTHER = ["https://github.com", "someone", "tool", "releases", "download", "v1", "tool.tar.gz"].join("/");

const lines = (file, text) => findReleaseDownloads([{ file, text }]).map((one) => one.line);

describe("a build of Numen is downloaded from dl.numen.md", () => {
  it("fails a file of a GitHub release of Numen, by tag or the latest", () => {
    assert.equal(isReleaseDownload(DOWNLOAD), true);
    assert.equal(isReleaseDownload(LATEST), true);
    assert.equal(isReleaseDownload(DOWNLOAD.replace("https://github.com", "https://www.github.com")), true);
    assert.equal(isReleaseDownload(DOWNLOAD.replace("jiva-studio/numen", "Jiva-Studio/Numen")), true);
  });

  it("passes the release page, another repository, dl.numen.md and a text that is no address", () => {
    assert.equal(isReleaseDownload(PAGE), false);
    assert.equal(isReleaseDownload(OTHER), false);
    assert.equal(isReleaseDownload("https://dl.numen.md/releases/v2026.1.1/numen-linux-amd64.tar.gz"), false);
    assert.equal(isReleaseDownload(`curl -L ${DOWNLOAD}`), false);
  });

  it("reads the string values of JSON", () => {
    assert.deepEqual(lines("tools/x/release.json", `{\n  "version": "2026.1.1",\n  "url": "${DOWNLOAD}"\n}\n`), [3]);
  });

  it("reads the string values of YAML", () => {
    assert.deepEqual(lines(".github/workflows/x.yml", `jobs:\n  a:\n    env:\n      URL: ${LATEST}\n`), [4]);
  });

  it("reads the links, images and link definitions of Markdown, not its text", () => {
    const text = `# Install\n\n[get](${DOWNLOAD})\n\n![shot](${LATEST})\n\n[ref]: ${DOWNLOAD}\n\nThe text ${DOWNLOAD} is no link.\n`;
    assert.deepEqual(lines("docs/install.md", text), [3, 5, 7]);
  });

  it("reads the words of a shell script", () => {
    assert.deepEqual(lines("tools/x/fetch.sh", `#!/usr/bin/env bash\nset -e\ncurl -fsSL "${DOWNLOAD}" -o numen.tar.gz\n`), [3]);
  });

  it("reads the string literals of a script, a template head included", () => {
    const tag = "${tag}";
    const text = `const a = '${DOWNLOAD}'\nconst b = \`${REPOSITORY}/releases/download/${tag}/numen.tar.gz\`\n`;
    assert.deepEqual(lines("tools/x/fetch.mjs", text), [1, 2]);
  });

  it("reads the string literals of Go", () => {
    assert.deepEqual(lines("tools/x/main.go", `package main\n\nconst url = "${LATEST}"\n`), [3]);
  });

  it("passes a file with no such address", () => {
    assert.deepEqual(lines("tools/x/release.json", `{ "notes": "${PAGE}", "url": "${OTHER}" }`), []);
  });
});

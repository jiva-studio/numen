import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findReleaseDownloads, isReadFile } from "./check.mjs";

// Written in two parts, so the check does not find the addresses of its own test.
const RELEASES = "github.com/jiva-studio/" + "numen/releases";

const find = (text) => findReleaseDownloads([{ file: "README.md", text }]).map(({ line, symbol }) => [line, symbol]);

describe("a build of Numen is downloaded from dl.numen.md", () => {
  it("fails a link to the latest release and to a release of a version", () => {
    const text = [
      "# Numen",
      `[.dmg](https://${RELEASES}/latest/download/numen-macos.dmg)`,
      `url=https://${RELEASES}/download/v2026.11.8/numen-linux-amd64.tar.gz`,
    ].join("\n");
    assert.deepEqual(find(text), [
      [2, `${RELEASES}/latest/download/: link to dl.numen.md/releases/ instead`],
      [3, `${RELEASES}/download/: link to dl.numen.md/releases/ instead`],
    ]);
  });

  it("passes the download host, the release pages and the releases of other projects", () => {
    const text = [
      "https://dl.numen.md/releases/latest/numen-macos.dmg",
      `https://${RELEASES}/tag/v2026.12.0`,
      `https://${RELEASES}`,
      "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos",
    ].join("\n");
    assert.deepEqual(find(text), []);
  });

  it("does not read a changelog or the flake pinned in the tree", () => {
    assert.equal(isReadFile("CHANGELOG.md"), false);
    assert.equal(isReadFile("plugins/tools-x/CHANGELOG.md"), false);
    assert.equal(isReadFile("tools/build-nix/release.json"), false);
    assert.equal(isReadFile("README.md"), true);
  });
});

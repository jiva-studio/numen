import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";
import { findBinaryArtifacts, findWrappersWithoutDownload, readDistributionVersion } from "./check.mjs";

const CHECKS_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../..");
const JAR = Buffer.from([0x50, 0x4b, 0x03, 0x04, 0x14, 0x00, 0x08, 0x08, 0x00, 0x00]);
const ELF = Buffer.from([0x7f, 0x45, 0x4c, 0x46, 0x02, 0x01, 0x01, 0x00, 0x00, 0x00]);
const PNG = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00]);
const PROPERTIES = "distributionBase=GRADLE_USER_HOME\ndistributionUrl=https\\://services.gradle.org/distributions/gradle-8.14.8-all.zip\n";
const SHA = "ad16bca46cb71bb5887c546860d93992aeee35c1fdaf4a242b0a612375d937e0";

const BLOCK = [
  'WRAPPER_JAR=$APP_HOME/gradle/wrapper/gradle-wrapper.jar',
  'if [ ! -f "$WRAPPER_JAR" ] ; then',
  "    WRAPPER_URL=https://raw.githubusercontent.com/gradle/gradle/v8.14.8/gradle/wrapper/gradle-wrapper.jar",
  `    WRAPPER_SHA256=${SHA}`,
  '    curl -fsSL "$WRAPPER_URL" -o "$WRAPPER_JAR.tmp" || die "ERROR: failed to download $WRAPPER_URL"',
  "    if command -v sha256sum >/dev/null 2>&1 ; then",
  '        WRAPPER_DIGEST=$( sha256sum "$WRAPPER_JAR.tmp" )',
  "    else",
  '        WRAPPER_DIGEST=$( shasum -a 256 "$WRAPPER_JAR.tmp" )',
  "    fi",
  '    if [ "${WRAPPER_DIGEST%% *}" != "$WRAPPER_SHA256" ] ; then',
  '        rm -f "$WRAPPER_JAR.tmp"',
  '        die "ERROR: checksum mismatch for $WRAPPER_URL"',
  "    fi",
  '    mv "$WRAPPER_JAR.tmp" "$WRAPPER_JAR"',
  "fi",
].join("\n");
const START = [
  "set -- \\",
  '        "-Dorg.gradle.appname=$APP_BASE_NAME" \\',
  '        -jar "$APP_HOME/gradle/wrapper/gradle-wrapper.jar" \\',
  '        "$@"',
  'exec "$JAVACMD" "$@"',
].join("\n");
const HEAD = '#!/bin/sh\ndie () {\n    echo "$*"\n    exit 1\n} >&2\nAPP_HOME=$( cd -P "${APP_HOME:-./}" > /dev/null && printf \'%s\\n\' "$PWD" ) || exit\n';

/** A gradlew as the wrapper task of build.gradle writes it, changed by edit. */
const writeGradlew = (edit = (block) => block) => `${HEAD}${edit(BLOCK)}\nCLASSPATH="\\\\\\"\\\\\\""\n${START}\n`;

const createWrapper = (overrides) => ({ dir: "apps/mobile/notes/android", properties: PROPERTIES, gradlew: writeGradlew(), hasBatch: false, isJarIgnored: true, ...overrides });
const getSymbols = (wrappers) => findWrappersWithoutDownload(wrappers).map((one) => one.symbol);
const getGaps = (edit) => getSymbols([createWrapper({ gradlew: writeGradlew(edit) })]);
const dropLine = (pattern) => (block) => block.split("\n").filter((line) => !line.includes(pattern)).join("\n");

describe("a committed binary", () => {
  it("fails a jar, an executable without an extension and an ELF named as text", () => {
    assert.deepEqual(
      findBinaryArtifacts([
        { file: "apps/mobile/notes/android/gradle/wrapper/gradle-wrapper.jar", head: JAR },
        { file: "tools/bin/numen", head: ELF },
        { file: "notes.txt", head: ELF },
      ]).map((one) => one.file),
      ["apps/mobile/notes/android/gradle/wrapper/gradle-wrapper.jar", "tools/bin/numen", "notes.txt"],
    );
  });

  it("passes an image, a text file with a binary extension and an empty file", () => {
    assert.deepEqual(
      findBinaryArtifacts([
        { file: "apps/landing/screen.png", head: PNG },
        { file: "libs/x/notes.a", head: Buffer.from("plain text\n") },
        { file: "libs/x/empty.jar", head: Buffer.alloc(0) },
        { file: "libs/x/MZ.md", head: Buffer.from("MZ is a text\n") },
      ]),
      [],
    );
  });
});

describe("the Gradle version of a wrapper", () => {
  it("reads the version of a bin and an all distribution", () => {
    assert.equal(readDistributionVersion(PROPERTIES), "8.14.8");
    assert.equal(readDistributionVersion("distributionUrl=https\\://services.gradle.org/distributions/gradle-9.1.0-bin.zip\n"), "9.1.0");
    assert.equal(readDistributionVersion("distributionBase=GRADLE_USER_HOME\n"), null);
  });
});

describe("a gradlew that downloads its jar", () => {
  it("passes the download of the version the properties name", () => {
    assert.deepEqual(getSymbols([createWrapper()]), []);
  });

  it("passes the gradlew of the repository", () => {
    const gradlew = fs.readFileSync(path.join(CHECKS_DIR, "../../apps/mobile/notes/android/gradlew"), "utf8");
    const properties = fs.readFileSync(path.join(CHECKS_DIR, "../../apps/mobile/notes/android/gradle/wrapper/gradle-wrapper.properties"), "utf8");
    assert.deepEqual(getSymbols([createWrapper({ gradlew, properties })]), []);
  });

  it("fails a gradlew written again from Gradle's template", () => {
    assert.deepEqual(getGaps(() => ""), ["gradlew does not download gradle-wrapper.jar; run ./gradlew wrapper to write the download back"]);
  });

  it("fails a download of another version than the properties name", () => {
    assert.deepEqual(getGaps((block) => block.replace("v8.14.8", "v8.14.7")), ["gradlew downloads gradle-wrapper.jar of 8.14.7, the properties name 8.14.8"]);
  });

  it("fails a download whose SHA-256 is not computed", () => {
    assert.deepEqual(getGaps((block) => block.replace("sha256sum \"", "cat \"").replace("shasum -a 256", "cat")), ["gradlew does not compute the SHA-256 of the downloaded jar"]);
  });

  it("fails a digest of another file than the download", () => {
    assert.deepEqual(getGaps((block) => block.replaceAll('sum "$WRAPPER_JAR.tmp"', 'sum "$WRAPPER_JAR"').replace('256 "$WRAPPER_JAR.tmp"', '256 "$WRAPPER_JAR"')), [
      "gradlew does not compute the SHA-256 of the downloaded jar",
    ]);
  });

  it("fails a digest compared with no pinned SHA-256", () => {
    assert.deepEqual(getGaps((block) => block.replace(SHA, "unknown")), ["gradlew does not stop on a SHA-256 other than the pinned one"]);
  });

  it("fails a mismatch that does not stop", () => {
    assert.deepEqual(getGaps(dropLine("checksum mismatch")), ["gradlew does not stop on a SHA-256 other than the pinned one"]);
  });

  it("fails a download that never becomes the jar Java runs", () => {
    assert.deepEqual(getGaps(dropLine("mv ")), ["gradlew does not move the download to the jar it runs"]);
  });

  it("fails a download after Java starts", () => {
    const gradlew = writeGradlew(() => "").replace(START, `${START}\n${BLOCK}`);
    assert.deepEqual(getSymbols([createWrapper({ gradlew })]), ["gradlew downloads gradle-wrapper.jar after it starts Java"]);
  });

  it("fails a jar git does not ignore, a gradlew.bat and a missing gradlew", () => {
    assert.deepEqual(getSymbols([createWrapper({ isJarIgnored: false, hasBatch: true, gradlew: null })]), [
      "gradle/wrapper/gradle-wrapper.jar is not ignored",
      "gradlew.bat runs a jar that is not in git; remove it",
      "no gradlew",
    ]);
  });
});

describe("the check on a tree", () => {
  const plant = (files) => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "binary-artifacts-"));
    for (const [file, content] of Object.entries(files)) {
      fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true });
      fs.writeFileSync(path.join(root, file), content);
    }
    for (const args of [["init", "-q"], ["add", "-A", "-f"], ["-c", "user.name=checks", "-c", "user.email=checks@invalid", "commit", "-q", "-m", "tree"]]) execFileSync("git", args, { cwd: root });
    return spawnSync("node", [path.join(CHECKS_DIR, "run.mjs"), "--only", "ts/binary-artifacts"], { env: { ...process.env, NUMEN_CHECKS_ROOT: root }, encoding: "utf8" });
  };
  const android = {
    "apps/mobile/notes/android/.gitignore": "gradle/wrapper/gradle-wrapper.jar\n",
    "apps/mobile/notes/android/gradle/wrapper/gradle-wrapper.properties": PROPERTIES,
    "apps/mobile/notes/android/gradlew": writeGradlew(),
  };

  it("passes a wrapper that downloads its jar", () => {
    const run = plant(android);
    assert.equal(run.status, 0, run.stdout + run.stderr);
  });

  it("rejects a committed wrapper jar", () => {
    const run = plant({ ...android, "apps/mobile/notes/android/gradle/wrapper/gradle-wrapper.jar": JAR });
    assert.notEqual(run.status, 0);
    assert.match(run.stdout + run.stderr, /apps\/mobile\/notes\/android\/gradle\/wrapper\/gradle-wrapper\.jar:1/);
  });

  it("rejects a gradlew without the download", () => {
    const run = plant({ ...android, "apps/mobile/notes/android/gradlew": "#!/bin/sh\n" });
    assert.notEqual(run.status, 0);
    assert.match(run.stdout + run.stderr, /apps\/mobile\/notes\/android\/gradlew:1/);
  });
});

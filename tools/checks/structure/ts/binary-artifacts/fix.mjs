import { createHash } from "node:crypto";
import fs from "node:fs";
import { pathToFileURL } from "node:url";
import { readDistributionVersion, SHA256, URL_PREFIX, URL_SUFFIX } from "./gradleWrapper.mjs";

const android = new URL("../../../../../apps/mobile/notes/android/", import.meta.url);
const template = fs.readFileSync(new URL("gradle/wrapper/download.sh.in", android), "utf8");
const begin = "# BEGIN gradle-wrapper.jar download\n";
const end = "# END gradle-wrapper.jar download\n";

async function fetchReleaseFile(url, request) {
  const response = await request(url, { signal: AbortSignal.timeout(30_000) });
  if (!response.ok) throw new Error(`Cannot download ${url} (HTTP ${response.status})`);
  return response;
}

/** The published digest belongs to the wrapper jar of the target version. */
export async function restoreDownload(gradlew, properties, request = fetch) {
  const version = readDistributionVersion(properties);
  if (!/^\d+\.\d+(?:\.\d+)?$/.test(version)) throw new Error("Expected a Gradle release version in distributionUrl");
  const start = gradlew.indexOf(begin);
  const finish = gradlew.indexOf(end);
  if ((start < 0) !== (finish < 0) || finish < start || start !== gradlew.lastIndexOf(begin) || finish !== gradlew.lastIndexOf(end)) {
    throw new Error("Expected at most one complete gradle-wrapper.jar download block");
  }
  const anchors = [...gradlew.matchAll(/^CLASSPATH=/gm)];
  const jarArgument = gradlew.indexOf(' -jar "$APP_HOME/gradle/wrapper/gradle-wrapper.jar"');
  const at = anchors[0]?.index;
  if (anchors.length !== 1 || jarArgument < at || finish >= at || (start < 0 && gradlew.includes("WRAPPER_JAR="))) {
    throw new Error("Expected a Gradle wrapper with one CLASSPATH assignment and a wrapper jar");
  }
  const url = `${URL_PREFIX}${version}${URL_SUFFIX}`;
  const checksum = await fetchReleaseFile(`https://services.gradle.org/distributions/gradle-${version}-wrapper.jar.sha256`, request);
  const sha256 = (await checksum.text()).trim();
  if (!SHA256.test(sha256)) throw new Error("Invalid Gradle wrapper SHA-256");
  const jar = await fetchReleaseFile(url, request);
  if (createHash("sha256").update(Buffer.from(await jar.arrayBuffer())).digest("hex") !== sha256) {
    throw new Error(`SHA-256 mismatch for ${url}`);
  }
  const block = template.replace("@URL@", url).replace("@SHA256@", sha256);
  if (start >= 0) return gradlew.slice(0, start) + block + gradlew.slice(finish + end.length);
  return gradlew.slice(0, at) + block + "\n" + gradlew.slice(at);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  const file = new URL("gradlew", android);
  const gradlew = fs.readFileSync(file, "utf8");
  const properties = fs.readFileSync(new URL("gradle/wrapper/gradle-wrapper.properties", android), "utf8");
  const fixed = await restoreDownload(gradlew, properties);
  if (fixed !== gradlew) fs.writeFileSync(file, fixed);
}

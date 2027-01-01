import path from "node:path";

export const URL_PREFIX = "https://raw.githubusercontent.com/gradle/gradle/v";
export const URL_SUFFIX = "/gradle/wrapper/gradle-wrapper.jar";
export const SHA256 = /^[0-9a-f]{64}$/;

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

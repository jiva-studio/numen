import fs from "node:fs";
import path from "node:path";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../lib/graph.mjs";

const SITE = "https://numen.md/";
const MANIFEST = /^plugins\/[^/]+\/manifest\.json$/;

/** The path of the document under `legal/` the site builds the page of an address from, or undefined for an address outside the site. */
export function getLegalFile(url) {
  if (!url.startsWith(SITE)) return undefined;
  const page = url.slice(SITE.length).replace(/[?#].*$/, "").replace(/\/+$/, "");
  return `legal/${page}.md`;
}

/**
 * The legal addresses of the manifests that point at a page of the site that no document of `legal/` builds.
 *
 * @param {Array<{ file: string, text: string }>} manifests The manifests, with their text
 * @param {Iterable<string>} tracked The tracked files of the tree
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findMissingLegalPages(manifests, tracked) {
  const documents = new Set(tracked);
  const findings = [];
  let read = 0;
  for (const { file, text } of manifests) {
    for (const one of JSON.parse(text).legal ?? []) {
      read += 1;
      const document = getLegalFile(one.url ?? "");
      if (document !== undefined && !documents.has(document)) {
        findings.push({ file, line: 1, symbol: `${one.url} has no page: ${document} does not exist` });
      }
    }
  }
  return { findings, read };
}

export function verifyLegalAddressesHavePages() {
  const tracked = listTrackedFiles();
  const manifests = tracked
    .filter((file) => MANIFEST.test(file))
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8") }));
  const one = findMissingLegalPages(manifests, tracked);
  requireMatches("Legal documents of plugins", one.read);
  failOnFindings("A manifest names a page of numen.md that no document of legal/ builds", one.findings);
}

export const LEGAL_PAGE_VERIFIERS = [
  {
    id: "legal-addresses-have-pages",
    scope: "plugins",
    module: "legal-pages",
    name: "The numen.md Addresses of the Legal Documents in a Plugin Manifest Have a Page Built from legal/",
    run: verifyLegalAddressesHavePages,
  },
];

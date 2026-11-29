import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findMissingLegalPages, getLegalFile } from "./check.mjs";

const TRACKED = ["legal/terms.md", "legal/sync/terms.md", "legal/sync/privacy.md"];

const manifest = (...urls) => ({
  file: "plugins/tools-x/manifest.json",
  text: JSON.stringify({ legal: urls.map((url, index) => ({ id: `d${index}`, title: "D", url })) }),
});

const missing = (...urls) => findMissingLegalPages([manifest(...urls)], TRACKED).findings.map((one) => one.symbol);

describe("a legal address of a manifest has a page", () => {
  it("passes the addresses of documents of legal/, nested or not, with a slash, a query or an anchor", () => {
    assert.deepEqual(missing("https://numen.md/terms", "https://numen.md/sync/terms", "https://numen.md/sync/privacy/", "https://numen.md/sync/terms?x=1#a"), []);
  });

  it("fails an address of the site that no document builds", () => {
    assert.deepEqual(missing("https://numen.md/sync/refunds", "https://numen.md/sync/terms"), [
      "https://numen.md/sync/refunds has no page: legal/sync/refunds.md does not exist",
    ]);
  });

  it("fails the root of the site, which no document builds", () => {
    assert.deepEqual(missing("https://numen.md/"), ["https://numen.md/ has no page: legal/.md does not exist"]);
  });

  it("leaves an address of another site alone", () => {
    assert.equal(getLegalFile("https://example.org/terms"), undefined);
    assert.deepEqual(missing("https://example.org/terms"), []);
  });

  it("counts the addresses it read", () => {
    assert.equal(findMissingLegalPages([manifest("https://numen.md/terms", "https://example.org/a"), { file: "plugins/y/manifest.json", text: "{}" }], TRACKED).read, 2);
  });
});

import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { after, describe, it } from "node:test";
import { Linter } from "eslint";
import { createPlainLibraryConfig } from "./base-eslint.mjs";

const project = fs.mkdtempSync(path.join(os.tmpdir(), "lint-layers-plain-library-"));
fs.writeFileSync(
  path.join(project, "tsconfig.json"),
  JSON.stringify({ compilerOptions: { lib: ["ES2022", "DOM"], strict: true, target: "ES2022", module: "ESNext", skipLibCheck: true }, include: ["**/*.ts"] }),
);
after(() => fs.rmSync(project, { recursive: true, force: true }));

/** The messages a rule reports in a file planted at `name` in a plain library. */
function findRuleReports(name, source, ruleId) {
  const file = path.join(project, name);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, source);
  return new Linter({ cwd: project })
    .verify(source, createPlainLibraryConfig(project), { filename: file })
    .filter((message) => message.ruleId === ruleId)
    .map((message) => `${message.line} ${message.messageId}`);
}

const NINE_FUNCTIONS = [
  "const run = (): number => 1",
  "export function createRunner() {",
  "  return { a: run, b: run, c: run, d: run, e: run, f: run, g: run, h: run, i: run }",
  "}",
].join("\n");

describe("the factory size rule in a plain library", () => {
  it("fails a factory that returns nine functions", () => {
    assert.deepEqual(findRuleReports("src/runner.ts", NINE_FUNCTIONS, "numen/max-composable-return-properties"), ["3 tooManyReturnedProperties"]);
  });

  it("passes the same factory under testing/ and fixtures/", () => {
    assert.deepEqual(findRuleReports("src/testing/runner.ts", NINE_FUNCTIONS, "numen/max-composable-return-properties"), []);
    assert.deepEqual(findRuleReports("src/fixtures/runner.ts", NINE_FUNCTIONS, "numen/max-composable-return-properties"), []);
  });
});

describe("the discipline rules in a plain library", () => {
  it("fails a double type assertion, a comment-only catch and an object-literal type assertion in sources and tests", () => {
    for (const suffix of [".ts", ".test.ts"]) {
      assert.deepEqual(
        findRuleReports(`src/cast${suffix}`, "export const read = (value: string) => value as unknown as number\n", "numen/no-double-type-assertion"),
        ["1 forbiddenDoubleAssertion"],
      );
      assert.deepEqual(
        findRuleReports(`src/swallow${suffix}`, "export function run(fn: () => void) { try { fn() } catch { /* ignore */ } }\n", "numen/no-comment-only-catch"),
        ["1 emptyCatch"],
      );
      assert.deepEqual(
        findRuleReports(`src/literal${suffix}`, "interface Box { n: number }\nexport const box = { n: 1 } as Box\n", "@typescript-eslint/consistent-type-assertions"),
        ["2 unexpectedObjectTypeAssertion"],
      );
    }
  });

  it("fails a style declaration read in testing/ and fixtures/ as well as tests", () => {
    const readStyle = "export const read = (el: HTMLElement) => el.style.left\n";
    assert.deepEqual(findRuleReports("src/testing/style.ts", readStyle, "numen/no-style-declaration-read"), ["1 forbiddenRead"]);
    assert.deepEqual(findRuleReports("src/fixtures/style.ts", readStyle, "numen/no-style-declaration-read"), ["1 forbiddenRead"]);
  });
});

import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { after, before, describe, it } from "node:test";
import {
  findDependencyViolations,
  findSliceRootSegmentViolations,
  getAllowedPackages,
  listCruiseRuns,
  listPackages,
} from "./check.mjs";

const json = (value) => JSON.stringify(value);

/** A repository in the layout of this one: libraries, a window and two plugins, with one violation of each rule. */
const FILES = {
  "libs/shared/protocol/package.json": json({ name: "@numen/protocol" }),
  "libs/shared/protocol/src/index.ts": "export const message = 1\n",
  "libs/plugin/sdk-ts/package.json": json({ name: "@numen/plugin-sdk" }),
  "libs/plugin/sdk-ts/src/index.ts": [
    "import { slots } from './slots'",
    "import { menu } from './slots/menu'",
    "import { helper } from './testing/helper'",
    "export const sdk = [slots, menu, helper]",
    "",
  ].join("\n"),
  "libs/plugin/sdk-ts/src/slots/index.ts": "import { menu } from './menu'\nexport const slots = menu\n",
  "libs/plugin/sdk-ts/src/slots/menu.ts": "export const menu = 1\n",
  "libs/plugin/sdk-ts/src/commands/index.ts": "import { slots } from '../slots'\nexport const commands = slots\n",
  "libs/plugin/sdk-ts/src/commands/run.ts": "import { menu } from '../slots/menu'\nexport const run = menu\n",
  "libs/plugin/sdk-ts/src/testing/helper.ts": "import { run } from '../commands/run'\nexport const helper = run\n",
  "libs/ui/components/package.json": json({ name: "@numen/ui" }),
  "libs/ui/components/src/index.ts": "export const button = 1\n",
  "libs/mystery/package.json": json({ name: "@numen/mystery" }),
  "libs/mystery/src/index.ts": "export const mystery = 1\n",
  "plugins/alpha/package.json": json({ name: "@numen/alpha" }),
  "plugins/alpha/frontend/index.ts": [
    "import { sdk } from '@numen/plugin-sdk'",
    "import { message } from '@numen/protocol'",
    "import { beta } from '../../beta/frontend/index'",
    "export const alpha = [sdk, message, beta]",
    "",
  ].join("\n"),
  "plugins/beta/package.json": json({ name: "@numen/beta" }),
  "plugins/beta/frontend/index.ts": "import { button } from '@numen/ui'\nexport const beta = button\n",
  "apps/window/package.json": json({ name: "@numen/window" }),
  "apps/window/tsconfig.json": json({ compilerOptions: { baseUrl: ".", paths: { "@/*": ["./src/*"] } } }),
  "apps/window/src/first.ts": "import { second } from './second'\nexport const first = second\n",
  "apps/window/src/second.ts": "import { first } from '@/first'\nexport const second = () => first\n",
  "apps/window/src/typed.ts": "import type { Other } from './other'\nexport const typed: Other = 1\n",
  "apps/window/src/other.ts": "import { typed } from './typed'\nexport type Other = number\nexport const other = typed\n",
  "apps/window/src/plugin.ts": "import { sdk } from '@numen/plugin-sdk'\nexport const plugin = sdk\n",
  "apps/window/src/task.ts": "import { acp } from '@numen/plugin-sdk/contracts'\nexport const task = acp\n",
  "apps/window/src/note/lib/count.ts": "import { view } from '../ui/view'\nexport const count = view\n",
  "apps/window/src/note/ui/view.ts": "export const view = 1\n",
  "apps/window/src/settings/index.ts": "import { createPage } from './model/createPage'\nimport { tab } from './ui/tab'\nexport const page = [createPage, tab]\n",
  "apps/window/src/settings/useTabKind.ts": "import { tab } from './ui/tab'\nexport const tabKind = tab\n",
  "apps/window/src/settings/words.ts": "export const WORDS = { title: 'Settings' }\n",
  "apps/window/src/settings/model/createPage.ts": "import { tabKind } from '../useTabKind'\nexport const createPage = tabKind\n",
  "apps/window/src/settings/model/clean.ts": "import { WORDS } from '../words'\nexport const clean = WORDS\n",
  "apps/window/src/settings/ui/tab.ts": "export const tab = 1\n",
};

describe("the dependency graph over a repository with a violation of each rule", () => {
  let root;
  let result;
  before(() => {
    root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "dependency-graph-")));
    for (const [name, text] of Object.entries(FILES)) {
      fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
      fs.writeFileSync(path.join(root, name), text);
    }
    result = findDependencyViolations(root);
  });
  after(() => fs.rmSync(root, { recursive: true, force: true }));

  const rulesOf = (file) => [...new Set(result.findings.filter((one) => one.file === file).map((one) => one.symbol.split(":")[0]))];

  it("fails a library that the package matrix has no row for", () => {
    assert.deepEqual(
      result.findings.filter((one) => one.symbol.startsWith("library ")).map((one) => `${one.file} ${one.symbol}`),
      ["libs/mystery/package.json library @numen/mystery has no row in the package matrix"],
    );
  });

  it("runs the window whose tsconfig declares paths on its own", () => {
    const runs = listCruiseRuns(root);
    assert.deepEqual(runs.find((run) => run.tsConfig)?.roots, ["apps/window/src"]);
    assert.ok(result.cruised >= Object.keys(FILES).length / 2);
  });

  it("reports a plugin that imports the schema and a file of another plugin", () => {
    assert.deepEqual(rulesOf("plugins/alpha/frontend/index.ts").sort(), ["plugins-alpha-reaches-only-its-packages", "plugins-alpha-stays-in-its-directory"]);
    assert.deepEqual(rulesOf("plugins/beta/frontend/index.ts"), []);
  });

  it("reports a window that imports the plugin SDK, and not one that imports its contracts", () => {
    assert.deepEqual(rulesOf("apps/window/src/plugin.ts"), ["apps-window-reaches-only-its-packages"]);
    assert.deepEqual(rulesOf("apps/window/src/task.ts"), []);
  });

  it("reports a runtime cycle closed through the alias, and not one only a type import closes", () => {
    assert.ok(rulesOf("apps/window/src/first.ts").includes("no-circular"));
    assert.deepEqual(rulesOf("apps/window/src/typed.ts"), []);
    assert.deepEqual(rulesOf("apps/window/src/other.ts"), []);
  });

  it("reports a lib segment that imports the ui segment of its slice", () => {
    assert.deepEqual(rulesOf("apps/window/src/note/lib/count.ts"), ["segment-lib-imports-no-higher-segment"]);
  });

  it("reports a model segment that reaches the ui segment through a file at the slice root", () => {
    assert.deepEqual(rulesOf("apps/window/src/settings/model/createPage.ts"), ["segment-model-imports-no-higher-segment"]);
    assert.deepEqual(rulesOf("apps/window/src/settings/model/clean.ts"), []);
    assert.deepEqual(rulesOf("apps/window/src/settings/index.ts"), []);
  });

  it("reports a file that imports a folder of its flat library by a deeper file than the index", () => {
    assert.deepEqual(rulesOf("libs/plugin/sdk-ts/src/index.ts"), ["area-imported-through-its-index"]);
    assert.deepEqual(rulesOf("libs/plugin/sdk-ts/src/commands/run.ts"), ["area-imported-through-its-index"]);
    assert.deepEqual(rulesOf("libs/plugin/sdk-ts/src/testing/helper.ts"), ["area-imported-through-its-index"]);
    assert.deepEqual(rulesOf("libs/plugin/sdk-ts/src/commands/index.ts"), []);
    assert.deepEqual(rulesOf("libs/plugin/sdk-ts/src/slots/index.ts"), []);
  });
});

describe("the packages a package may depend on", () => {
  const packages = [
    { dir: "libs/shared/protocol", name: "@numen/protocol", kind: "library" },
    { dir: "libs/plugin/sdk-ts", name: "@numen/plugin-sdk", kind: "library" },
    { dir: "libs/core/client", name: "@numen/core-client", kind: "library" },
    { dir: "apps/window", name: "@numen/window", kind: "application" },
    { dir: "plugins/alpha", name: "@numen/alpha", kind: "plugin" },
  ];
  it("gives a plugin the SDK and the UI, a window every library but the SDK and the schema, a library its row", () => {
    assert.deepEqual(getAllowedPackages(packages[4], packages), ["@numen/plugin-sdk", "@numen/ui"]);
    assert.deepEqual(getAllowedPackages(packages[3], packages), ["@numen/core-client"]);
    assert.deepEqual(getAllowedPackages(packages[2], packages, { "@numen/core-client": ["@numen/protocol"] }), ["@numen/protocol"]);
    assert.equal(getAllowedPackages(packages[2], packages, {}), null);
  });
  it("reads the packages of this repository", () => {
    const kinds = new Set(listPackages(path.resolve(import.meta.dirname, "../../../../..")).map((one) => one.kind));
    assert.deepEqual([...kinds].sort(), ["application", "library", "plugin"]);
  });
});

describe("segment direction through files at the root of a slice", () => {
  const mod = (source, ...resolved) => ({
    source,
    dependencies: resolved.map((file) => ({ module: file, resolved: file, couldNotResolve: false })),
  });

  it("follows multiple slice-root hops and stops at cycles", () => {
    const modules = [
      mod("apps/w/src/pages/s/lib/calc.ts", "apps/w/src/pages/s/a.ts"),
      mod("apps/w/src/pages/s/a.ts", "apps/w/src/pages/s/b.ts"),
      mod("apps/w/src/pages/s/b.ts", "apps/w/src/pages/s/a.ts", "apps/w/src/pages/s/model/store.ts"),
      mod("apps/w/src/pages/s/model/store.ts"),
    ];
    assert.deepEqual(findSliceRootSegmentViolations(modules), [
      {
        file: "apps/w/src/pages/s/lib/calc.ts",
        line: 1,
        symbol: "segment-lib-imports-no-higher-segment: apps/w/src/pages/s/a.ts -> apps/w/src/pages/s/b.ts -> apps/w/src/pages/s/model/store.ts",
      },
    ]);
  });

  it("allows lower segments and another slice's ui reached through a slice-root file", () => {
    const modules = [
      mod("apps/w/src/pages/s/model/page.ts", "apps/w/src/pages/s/types.ts"),
      mod("apps/w/src/pages/s/types.ts", "apps/w/src/pages/s/lib/helper.ts", "apps/w/src/entities/tab/index.ts"),
      mod("apps/w/src/pages/s/lib/helper.ts"),
      mod("apps/w/src/entities/tab/index.ts", "apps/w/src/entities/tab/ui/Pane.vue"),
      mod("apps/w/src/entities/tab/ui/Pane.vue"),
    ];
    assert.deepEqual(findSliceRootSegmentViolations(modules), []);
  });

  it("catches nested segment folders, unranked subdirectories, and test-named helpers in shipped paths", () => {
    const modules = [
      mod("apps/w/src/pages/s/model/lib/nested.ts", "apps/w/src/pages/s/root.ts"),
      mod("apps/w/src/pages/s/root.ts", "apps/w/src/pages/s/ui/pane.ts"),
      mod("apps/w/src/pages/s/model/viaConfig.ts", "apps/w/src/pages/s/bridge.ts"),
      mod("apps/w/src/pages/s/bridge.ts", "apps/w/src/pages/s/config/delegate.ts"),
      mod("apps/w/src/pages/s/config/delegate.ts", "apps/w/src/pages/s/ui/pane.ts"),
      mod("apps/w/src/pages/s/model/viaTest.ts", "apps/w/src/pages/s/helper.test.ts"),
      mod("apps/w/src/pages/s/helper.test.ts", "apps/w/src/pages/s/ui/pane.ts"),
      mod("apps/w/src/pages/s/model/viaSegmentTest.ts", "apps/w/src/pages/s/bridgeTest.ts"),
      mod("apps/w/src/pages/s/bridgeTest.ts", "apps/w/src/pages/s/model/pane.test.ts"),
      mod("apps/w/src/pages/s/model/pane.test.ts", "apps/w/src/pages/s/ui/pane.ts"),
      mod("apps/w/src/pages/s/ui/pane.ts"),
    ];
    assert.deepEqual(findSliceRootSegmentViolations(modules), [
      {
        file: "apps/w/src/pages/s/model/lib/nested.ts",
        line: 1,
        symbol: "segment-model-imports-no-higher-segment: apps/w/src/pages/s/root.ts -> apps/w/src/pages/s/ui/pane.ts",
      },
      {
        file: "apps/w/src/pages/s/model/viaConfig.ts",
        line: 1,
        symbol: "segment-model-imports-no-higher-segment: apps/w/src/pages/s/bridge.ts -> apps/w/src/pages/s/config/delegate.ts -> apps/w/src/pages/s/ui/pane.ts",
      },
      {
        file: "apps/w/src/pages/s/model/viaTest.ts",
        line: 1,
        symbol: "segment-model-imports-no-higher-segment: apps/w/src/pages/s/helper.test.ts -> apps/w/src/pages/s/ui/pane.ts",
      },
      {
        file: "apps/w/src/pages/s/model/viaSegmentTest.ts",
        line: 1,
        symbol: "segment-model-imports-no-higher-segment: apps/w/src/pages/s/bridgeTest.ts -> apps/w/src/pages/s/model/pane.test.ts -> apps/w/src/pages/s/ui/pane.ts",
      },
    ]);
  });
});

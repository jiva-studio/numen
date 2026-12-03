import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findHostTypesInModels, isModelOrUiFile } from "./check.mjs";

const PLUGIN = "plugins/views-title-bar/frontend";

const PLANTED = {
  [`${PLUGIN}/model/useTitleBarHosts.ts`]: "import { SLOT, type Disposable, type HostServices } from '@numen/plugin-sdk'\n\nexport function useTitleBarHosts(host: Pick<HostServices, 'ui' | 'vault'>) {\n  return host\n}\n",
  "plugins/views-agent-chat/frontend/model/settings.ts": "import {\n  SETTINGS_OPEN_COMMAND,\n  type HostServices,\n  type PluginContext,\n} from '@numen/plugin-sdk'\n\nexport const open = (plugin: Pick<PluginContext, 'identity'>, host: Pick<HostServices, 'ui'>) => host\n",
  "plugins/a/frontend/model/renamed.ts": "import type { HostServices as Services } from '@numen/plugin-sdk'\n\nexport type Ui = Pick<Services, 'ui'>\n",
  "plugins/a/frontend/ui/reexport.ts": "export type { PluginContext } from '@numen/plugin-sdk'\n",
  "plugins/a/frontend/feature/model/namespace.ts": "import * as sdk from '@numen/plugin-sdk'\n\nexport type Host = sdk.HostServices\nexport type Context = typeof sdk.PluginContext\n",
  "plugins/a/frontend/ui/inline.ts": "export type Host = import('@numen/plugin-sdk').HostServices\n",
  "plugins/a/frontend/ui/Card.vue": "<template><p /></template>\n\n<script setup lang=\"ts\">\nimport type { PluginContext } from '@numen/plugin-sdk'\n\ndefineProps<{ plugin: PluginContext }>()\n</script>\n",
  "plugins/a/frontend/model/subpath.ts": "import type { HostServices } from '@numen/plugin-sdk/host'\n",
  [`${PLUGIN}/index.ts`]: "import type { HostServices, PluginContext } from '@numen/plugin-sdk'\n\nexport const activate = (context: PluginContext, host: HostServices) => host\n",
  [`${PLUGIN}/api/titleBarHosts.ts`]: "import type { HostServices } from '@numen/plugin-sdk'\n\nexport const adapt = (host: Pick<HostServices, 'ui'>) => host.ui\n",
  [`${PLUGIN}/model/narrow.ts`]: "import type { SlotHost, SlotItem, Disposable } from '@numen/plugin-sdk'\n\nexport const watch = (slots: SlotHost): SlotItem[] => []\nexport type Stop = Disposable\n",
  [`${PLUGIN}/model/local.ts`]: "import type { HostServices } from './types'\n\nexport type Ui = HostServices['ui']\n",
  [`${PLUGIN}/model/other.ts`]: "import type { HostServices } from '@other/sdk'\n\nexport type Ui = HostServices['ui']\n",
  [`${PLUGIN}/model/useTitleBarHosts.test.ts`]: "import type { HostServices } from '@numen/plugin-sdk'\n\nexport const fake = {} as HostServices\n",
  "libs/ui/components/src/ui/Host.ts": "import type { HostServices } from '@numen/plugin-sdk'\n\nexport type H = HostServices\n",
  "plugins/b/backend/model/host.ts": "import type { HostServices } from '@numen/plugin-sdk'\n",
};

const PLANTED_HITS = new Set([
  `${PLUGIN}/model/useTitleBarHosts.ts`,
  "plugins/views-agent-chat/frontend/model/settings.ts",
  "plugins/a/frontend/model/renamed.ts",
  "plugins/a/frontend/ui/reexport.ts",
  "plugins/a/frontend/feature/model/namespace.ts",
  "plugins/a/frontend/ui/inline.ts",
  "plugins/a/frontend/ui/Card.vue",
  "plugins/a/frontend/model/subpath.ts",
]);

const planted = Object.entries(PLANTED).map(([file, text]) => ({ file, text }));

describe("the scope of the rule", () => {
  it("takes a shipped file below a model or ui folder of a plugin frontend", () => {
    assert.equal(isModelOrUiFile(`${PLUGIN}/model/a.ts`), true);
    assert.equal(isModelOrUiFile(`${PLUGIN}/feature/ui/A.vue`), true);
    assert.equal(isModelOrUiFile(`${PLUGIN}/index.ts`), false);
    assert.equal(isModelOrUiFile(`${PLUGIN}/api/a.ts`), false);
    assert.equal(isModelOrUiFile(`${PLUGIN}/model/a.test.ts`), false);
    assert.equal(isModelOrUiFile("plugins/b/backend/model/a.ts"), false);
    assert.equal(isModelOrUiFile("libs/ui/components/src/ui/a.ts"), false);
  });
});

describe("models take no host services", () => {
  it("reports each reference in a model or ui file, by import, rename, re-export, namespace, inline import and component", () => {
    const { findings } = findHostTypesInModels(planted);
    assert.deepEqual(
      findings.map(({ file, line, symbol }) => `${file}:${line} ${symbol}`),
      [
        `${PLUGIN}/model/useTitleBarHosts.ts:1 references HostServices of @numen/plugin-sdk`,
        "plugins/views-agent-chat/frontend/model/settings.ts:3 references HostServices of @numen/plugin-sdk",
        "plugins/views-agent-chat/frontend/model/settings.ts:4 references PluginContext of @numen/plugin-sdk",
        "plugins/a/frontend/model/renamed.ts:1 references HostServices of @numen/plugin-sdk",
        "plugins/a/frontend/ui/reexport.ts:1 references PluginContext of @numen/plugin-sdk",
        "plugins/a/frontend/feature/model/namespace.ts:3 references HostServices of @numen/plugin-sdk",
        "plugins/a/frontend/feature/model/namespace.ts:4 references PluginContext of @numen/plugin-sdk",
        "plugins/a/frontend/ui/inline.ts:1 references HostServices of @numen/plugin-sdk",
        "plugins/a/frontend/ui/Card.vue:4 references PluginContext of @numen/plugin-sdk",
        "plugins/a/frontend/model/subpath.ts:1 references HostServices of @numen/plugin-sdk",
      ],
    );
  });
});

describe("the files that may name the host", () => {
  it("passes the entry, api files, narrow SDK types, other packages and tests", () => {
    const { findings, read } = findHostTypesInModels(planted.filter(({ file }) => !PLANTED_HITS.has(file)));
    assert.deepEqual(findings, []);
    assert.equal(read, 3);
  });
});

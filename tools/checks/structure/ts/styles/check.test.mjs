import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { after, afterEach, before, beforeEach, describe, it } from "node:test";
import stylelint from "stylelint";
import config from "../../../../../stylelint.config.mjs";
import { findScaledTokens, isTokenFile, readDeclaredTokens } from "../../../../lint-layers/stylelint-plugin.mjs";
import { REPO_ROOT } from "../../../lib/graph.mjs";
import { findSheetsWithoutTitleBar } from "./check.mjs";

describe("the style rules", () => {
  let tokens;
  before(() => {
    tokens = fs.mkdtempSync(path.join(os.tmpdir(), "style-tokens-"));
    fs.mkdirSync(path.join(tokens, "tokens"));
    fs.writeFileSync(path.join(tokens, "tokens", "tokens.css"), ":root { --numen-ink: light-dark(#000, #fff); }\n");
  });
  after(() => fs.rmSync(tokens, { recursive: true, force: true }));

  /** The rules stylelint reports for `code` written at `file`, a path below the repository root that need not exist. */
  const lint = async (file, code) => {
    const { results } = await stylelint.lint({
      code,
      codeFilename: path.join(REPO_ROOT, file),
      config: { ...config, rules: { ...config.rules, "numen/known-token": [true, { root: tokens }] } },
      configBasedir: REPO_ROOT,
    });
    return [...results[0].warnings.map((one) => one.rule), ...(results[0].invalidOptionWarnings ?? []).map((one) => one.text)];
  };

  it("rejects a color literal outside a token or theme file", async () => {
    assert.deepEqual(await lint("view/a.css", "a { color: #fff; }"), ["color-no-hex"]);
    assert.deepEqual(await lint("view/a.css", "a { color: rgb(0 0 0); }"), ["function-disallowed-list"]);
    assert.deepEqual(await lint("view/a.css", "a { color: red; }"), ["color-named"]);
  });

  it("rejects a color literal in the style block of a component", async () => {
    assert.deepEqual(await lint("view/View.vue", "<template><p /></template>\n<style scoped>\np { color: #fff; }\n</style>\n"), ["color-no-hex"]);
  });

  it("rejects a var() fallback, a token declared outside a token file and a token no token file declares", async () => {
    assert.deepEqual(await lint("view/a.css", "a { color: var(--numen-ink, inherit); }"), ["numen/no-var-fallback"]);
    assert.deepEqual(await lint("view/a.css", "a { --numen-ink: inherit; }"), ["numen/no-token-declaration"]);
    assert.deepEqual(await lint("view/a.css", "a { color: var(--numen-missing); }"), ["numen/known-token"]);
  });

  it("accepts a declared token, a local property, and colors in token and theme files", async () => {
    assert.deepEqual(await lint("view/a.css", "a { --gap: 0.25rem; margin: var(--gap); color: var(--numen-ink); }"), []);
    assert.deepEqual(await lint("view/tokens/tokens.css", ":root { --numen-ink: light-dark(#000, rgb(255 255 255)); }"), []);
    assert.deepEqual(await lint("view/themes/dark.css", ":root { --numen-ink: white; }"), []);
  });
});

describe("the rule on a border and a radius", () => {
  /** The rules stylelint reports for `code` written as a stylesheet. */
  const lint = async (code) => {
    const { results } = await stylelint.lint({ code, codeFilename: path.join(REPO_ROOT, "view/a.css"), config, configBasedir: REPO_ROOT });
    return results[0].warnings.map((one) => one.rule);
  };

  it("rejects a border on one side in a rule that rounds the box", async () => {
    const rejected = ["numen/no-rounded-side-border"];
    assert.deepEqual(await lint("a { border-block-end: 1px solid currentColor; border-radius: var(--round); }"), rejected);
    assert.deepEqual(await lint("a { border-bottom: 1px solid currentColor; border-top-left-radius: var(--round); }"), rejected);
    assert.deepEqual(await lint("a { border-inline-start: 1px solid currentColor; border-radius: var(--round); }"), rejected);
    assert.deepEqual(await lint("a { @apply border-b rounded-md; }"), rejected);
  });

  it("accepts a border on one side without a radius, a radius with a border on every side, and a side border that draws nothing", async () => {
    assert.deepEqual(await lint("a { border-block-end: 1px solid currentColor; }"), []);
    assert.deepEqual(await lint("a { border: 1px solid currentColor; border-radius: var(--round); }"), []);
    assert.deepEqual(await lint("a { border-block-end: none; border-radius: var(--round); }"), []);
    assert.deepEqual(await lint("a { border-block-end: 1px solid currentColor; border-radius: 0; }"), []);
    assert.deepEqual(await lint("a { @apply border-b rounded-none; }"), []);
  });
});

describe("the rule on lengths", () => {
  /** The rules stylelint reports for `code` written at `file`. */
  const lint = async (file, code) => {
    const { results } = await stylelint.lint({
      code,
      codeFilename: path.join(REPO_ROOT, file),
      config,
      configBasedir: REPO_ROOT,
    });
    return results[0].warnings.map((one) => one.rule);
  };
  const rejected = ["numen/no-bare-length"];

  it("rejects a planted component that writes a px length straight on a property", async () => {
    const planted = "<template><p /></template>\n<style scoped>\np { padding: 5px; }\n</style>\n";
    assert.deepEqual(await lint("apps/desktop/notes/ui/src/Planted.vue", planted), rejected);
  });

  it("accepts a rem or em literal on a property, inside calc() and next to var()", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { gap: 0.5rem; margin-inline-start: 1.5em; padding: var(--pad) 0.3rem; inline-size: calc(100% - 2rem); }"), []);
  });

  it("rejects px on a property, a border wider than a hairline, and a unit that is neither px, rem nor em", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { outline: 2px solid currentColor; }"), rejected);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { border-radius: 4px; }"), rejected);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { border: 2px solid currentColor; }"), rejected);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { outline: 1px solid currentColor; }"), rejected);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { max-inline-size: 60ch; }"), rejected);
  });

  it("accepts a custom property in rem or em, whatever the length", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { --pad: 0.5rem; --icon: 1.25em; padding: var(--pad); inline-size: calc(var(--icon) * 2); }"), []);
    assert.deepEqual(await lint("apps/desktop/notes/ui/src/Planted.vue", "<template><p /></template>\n<style scoped>\np { --max-width: 40rem; --w: 1000rem; --pad: 0.3rem; }\n</style>\n"), []);
  });

  it("rejects a custom property in another absolute unit", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { --w: 12pt; --h: 3cm; }"), [...rejected, ...rejected]);
  });

  it("rejects px in a custom property, even when a token file declares it", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { --gap: 4px; }"), rejected);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { --hairline: 1px; }"), rejected);
  });

  it("accepts a 1px hairline border, zero, proportions and a length inside url()", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { border: 1px solid currentColor; border-block-end: 1px dashed currentColor; border-width: 1px; }"), []);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { margin: 0; padding: 0px; inline-size: 50%; block-size: 100vh; flex: 1 1 0%; opacity: 0.4; }"), []);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { background: url(icon-16px.png); transition-duration: 150ms; }"), []);
  });

  it("leaves a package outside the converted ones alone", async () => {
    assert.deepEqual(await lint("apps/docs/src/a.css", "a { gap: 5px; border-radius: 4px; --w: 1000rem; }"), []);
  });

  it("leaves the token files alone", async () => {
    assert.deepEqual(await lint("libs/ui/components/src/shared/tokens/tokens.css", ":root { --numen-hairline: 1px; --numen-radius: 4px; --numen-w: 1000rem; }"), []);
  });
});

describe("the rule on type", () => {
  /** The type rule reports for `code` written at `file`; the token files of the repository are not read here. */
  const lint = async (file, code) => {
    const { results } = await stylelint.lint({ code, codeFilename: path.join(REPO_ROOT, file), config, configBasedir: REPO_ROOT });
    return results[0].warnings.map((one) => one.rule).filter((rule) => rule === "numen/no-bare-typography");
  };
  const rejected = ["numen/no-bare-typography"];

  it("rejects a planted component that writes a font weight as a number", async () => {
    const planted = "<template><p /></template>\n<style scoped>\np { font-weight: 600; }\n</style>\n";
    assert.deepEqual(await lint("libs/ui/components/src/Planted.vue", planted), rejected);
  });

  it("rejects a number on a line height and on a letter spacing, with a unit or without one, and zero", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { line-height: 1.4; }"), rejected);
    assert.deepEqual(await lint("apps/desktop/notes/ui/src/a.css", "a { letter-spacing: -0.01em; }"), rejected);
    assert.deepEqual(await lint("apps/landing/src/a.css", "a { letter-spacing: 0; }"), rejected);
    assert.deepEqual(await lint("apps/mobile/notes/ui/src/a.css", "a { line-height: calc(1.2 * var(--numen-line-height)); }"), rejected);
  });

  it("accepts a token and a keyword", async () => {
    const code = "a { line-height: var(--numen-line-height); letter-spacing: var(--numen-caps-tracking); }";
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", code), []);
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { font-weight: inherit; line-height: normal; }"), []);
  });

  it("leaves the token files and a site that does not read the tokens alone", async () => {
    assert.deepEqual(await lint("libs/ui/components/src/shared/tokens/tokens.css", ":root { --numen-line-height: 1.35; }"), []);
    assert.deepEqual(await lint("apps/docs/src/a.css", "a { font-weight: 600; line-height: 1.7; }"), []);
  });
});

describe("the rule on the window chrome", () => {
  const lint = async (file, code) => {
    const { results } = await stylelint.lint({
      code,
      codeFilename: path.join(REPO_ROOT, file),
      config: {
        ...config,
        rules: { ...config.rules, "numen/known-token": [true, { root: REPO_ROOT }] },
        overrides: config.overrides.map((one) => (one.rules?.["numen/chrome-fixed-size"] ? { ...one, rules: { "numen/chrome-fixed-size": [true, { ...one.rules["numen/chrome-fixed-size"][1], root: REPO_ROOT }] } } : one)),
      },
      configBasedir: REPO_ROOT,
    });
    return results[0].warnings.map((one) => one.rule);
  };
  const rejected = ["numen/chrome-fixed-size"];

  it("rejects rem, a scale and a token that follows the root font size in the title bar, the status bar and a slot widget", async () => {
    assert.deepEqual(await lint("plugins/views-title-bar/frontend/ui/a.css", "a { --h: 2rem; }"), rejected);
    assert.deepEqual(await lint("plugins/views-status-bar/frontend/ui/a.css", "a { font-size: var(--numen-text-1); }"), rejected);
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", "a { --h: calc(1.25rem / var(--numen-interface-scale)); }"), [...rejected, ...rejected]);
    assert.deepEqual(await lint("plugins/views-tasks/frontend/ui/a.css", "a { border-radius: var(--numen-radius-tight); }"), rejected);
  });

  it("rejects rem in the style block of a slot widget", async () => {
    const planted = "<template><p /></template>\n<style scoped>\np { --pad: 0.5rem; }\n</style>\n";
    assert.deepEqual(await lint("plugins/tools-updater/frontend/ui/Planted.vue", planted), rejected);
  });

  it("exempts a popover a widget opens, its own class and its descendants, and still flags the widget around it", async () => {
    const css = ".sync__popover .sync__row { padding: 0.5rem; font-size: var(--numen-text-1); }\n.sync__popover { border-radius: var(--numen-radius-popup); inline-size: 20rem; }\n.sync__popover { .sync__row { gap: 1rem; } }";
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", css), []);
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", ".sync__chip { padding: 0.5rem; }"), rejected);
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", ".sync__popover { gap: 1rem; }\n.sync__row { gap: 1rem; }"), rejected);
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", ".sync__popover, .sync__chip { gap: 1rem; }"), rejected);
  });

  it("flags the parts of a bar that only mention a popover, and exempts the popup however it is nested", async () => {
    const at = "plugins/numen-sync/frontend/a.css";
    for (const css of [
      ".sync__popover-trigger { gap: 1rem; }",
      ".sync__popover-btn { gap: 1rem; }",
      ".sync__chip:has(.sync__popover) { gap: 1rem; }",
      ".sync__chip:not(.sync__popover) { gap: 1rem; }",
      ".popover-anchor .sync__chip { gap: 1rem; }",
      ".sync__chip[aria-expanded] { gap: 1rem; }",
      ".sync__popover ~ .sync__chip { gap: 1rem; }",
      ".sync { --popover-offset: 0.25rem; }",
      ".sync__chip { font-size: var(--numen-text-1); }",
      ".sync__popover, .sync__chip { gap: 1rem; }",
    ]) {
      assert.deepEqual(await lint(at, css), rejected, css);
    }
    for (const css of [
      ".sync__popover { & .sync__row { gap: 1rem; } &:hover { gap: 1rem; } }",
      "@media (width > 10px) { .sync__popover { gap: 1rem; } }",
      ".sync__popover-container .sync__row > .sync__cell { gap: 1rem; }",
      ".sync__popover .sync__row { font-size: var(--numen-text-1); }",
      ".sync { --popover-offset: calc(0.25 * var(--numen-chrome-unit)); }",
    ]) {
      assert.deepEqual(await lint(at, css), [], css);
    }
  });

  it("accepts the chrome tokens, em and the colors", async () => {
    const css = "a { --h: calc(1.25 * var(--numen-chrome-unit)); --gap: 0.5em; font-size: var(--numen-chrome-text-2); color: var(--numen-ink); border-radius: var(--numen-radius-pill); }";
    assert.deepEqual(await lint("plugins/numen-sync/frontend/a.css", css), []);
  });

  describe("a plugin that draws a bar widget and a settings view", () => {
    let root;
    const write = (name, text) => {
      fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
      fs.writeFileSync(path.join(root, name), text);
    };
    const css = "a { font-size: var(--numen-text-1); }";
    const lintFile = async (name) => {
      const { results } = await stylelint.lint({
        code: fs.readFileSync(path.join(root, name), "utf8"),
        codeFilename: path.join(root, name),
        configBasedir: REPO_ROOT,
        config: { plugins: config.plugins, ...(name.endsWith(".vue") ? { customSyntax: "postcss-html" } : {}), rules: { "numen/chrome-fixed-size": [true, { slots: ["titleBar", "statusBar"], root: REPO_ROOT }] } },
      });
      return results[0].warnings.map((one) => one.rule);
    };
    const mount = ({ widget = "", page = "", entry = "", widgetStyle = "" }) => {
      write("plugins/p/manifest.json", JSON.stringify({ contributes: { slots: [{ slot: "titleBar.status", view: "bar" }] } }));
      write("plugins/p/package.json", JSON.stringify({ main: "./frontend/index.ts" }));
      write(
        "plugins/p/frontend/index.ts",
        `import Widget from './ui/Widget.vue'\nimport Page from './ui/Page.vue'\n${entry}export const BAR = 'bar'\nexport const activate = (plugin) => {\n  plugin.register.addSlotView({ id: BAR, component: Widget })\n  plugin.register.addSettingsView({ id: 'page', component: Page })\n}\n`,
      );
      write("plugins/p/frontend/ui/Widget.vue", `<script setup lang="ts">\n${widget}\n</script>\n<template><p /></template>\n${widgetStyle}`);
      write("plugins/p/frontend/ui/Page.vue", `<script setup lang="ts">\n${page}\n</script>\n<template><p /></template>\n`);
      for (const name of ["card.css", "shared.css", "settings.css"]) write(`plugins/p/frontend/ui/${name}`, css);
    };
    beforeEach(() => {
      root = fs.mkdtempSync(path.join(os.tmpdir(), "chrome-plugin-"));
    });
    afterEach(() => fs.rmSync(root, { recursive: true, force: true }));

    it("leaves to the interface scale a stylesheet only the settings view imports, whatever its name", async () => {
      mount({ page: "import './card.css'\nimport './settings.css'" });
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), []);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/settings.css"), []);
    });

    it("rejects a stylesheet the widget imports, whatever its name", async () => {
      mount({ widget: "import './settings.css'", page: "import './card.css'" });
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/settings.css"), rejected);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), []);
    });

    it("rejects a stylesheet the widget reaches through another stylesheet", async () => {
      mount({ widget: "import './card.css'", page: "import './settings.css'" });
      write("plugins/p/frontend/ui/card.css", "@import './shared.css';\n" + css);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/shared.css"), rejected);
    });

    it("follows an @import of a bare name and of url() of a bare name, and ignores an external one", async () => {
      for (const rule of ["@import 'shared.css';", "@import url('shared.css');", "@import url(shared.css);"]) {
        mount({ widget: "import './card.css'", page: "import './shared.css'" });
        write("plugins/p/frontend/ui/card.css", `${rule}\n@import url('https://example.com/a.css');\n@import 'data:text/css,a{}';\n${css}`);
        assert.deepEqual(await lintFile("plugins/p/frontend/ui/shared.css"), rejected, rule);
      }
    });

    const registerWrapped = (declaration) => {
      mount({ page: "import './card.css'", widgetStyle: "<style>\np { --pad: 0.5rem; }\n</style>\n" });
      write(
        "plugins/p/frontend/index.ts",
        `import Widget from './ui/Widget.vue'\nimport Page from './ui/Page.vue'\nimport { wrap } from './ui/wrap.ts'\nexport const activate = (plugin, extra) => {\n  ${declaration}\n  plugin.register.addSlotView({ id: 'bar', component: wrap(component) })\n  plugin.register.addSettingsView({ id: 'page', component: Page })\n}\n`,
      );
      write("plugins/p/frontend/ui/wrap.ts", "export const wrap = (one) => one\n");
    };

    it("follows a local binding of the component to the module it takes the widget from", async () => {
      registerWrapped("const component = Widget");
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/Widget.vue"), rejected);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), []);
    });

    it("judges every file when a local binding of the component cannot be followed to an import", async () => {
      for (const declaration of ["const { component } = extra", "const component = extra", "let component\n  component = Widget"]) {
        registerWrapped(declaration);
        assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), rejected, declaration);
      }
    });

    it("rejects a stylesheet both the widget and the settings view import, one the entry imports and one nothing imports", async () => {
      mount({ widget: "import './shared.css'", page: "import './shared.css'\nimport './card.css'", entry: "import './ui/card.css'\n" });
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/shared.css"), rejected);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), rejected);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/settings.css"), rejected);
    });

    it("rejects the style block of the widget and leaves to the interface scale the style block of the settings view", async () => {
      mount({ widgetStyle: "<style>\np { --pad: 0.5rem; }\n</style>\n" });
      write("plugins/p/frontend/ui/Page.vue", "<template><p /></template>\n<style>\np { --pad: 0.5rem; }\n</style>\n");
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/Widget.vue"), rejected);
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/Page.vue"), []);
    });

    it("judges every file when the entry does not register the views of the bar in a way that can be followed", async () => {
      mount({ page: "import './card.css'" });
      write("plugins/p/frontend/index.ts", "export const activate = (plugin) => plugin.register.addSlotView(make())\n");
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), rejected);
    });

    it("judges every file when the options of a view can be overridden by a spread, a computed key or an accessor", async () => {
      for (const options of ["id: 'bar', component: Placeholder, ...extra", "...extra, id: 'bar', component: Placeholder", "id: 'bar', component: Placeholder, ['component']: extra", "id: 'bar', component: Placeholder, get component() { return extra }", "id: 'other', component: Placeholder, ...extra"]) {
        mount({ page: "import './card.css'", widgetStyle: "<style>\np { --pad: 0.5rem; }\n</style>\n" });
        write(
          "plugins/p/frontend/index.ts",
          `import Widget from './ui/Widget.vue'\nimport Page from './ui/Page.vue'\nconst Placeholder = {}\nexport const activate = (plugin, extra) => {\n  plugin.register.addSlotView({ ${options} })\n  plugin.register.addSlotView({ id: 'bar', component: Widget })\n  plugin.register.addSettingsView({ id: 'page', component: Page })\n}\n`,
        );
        for (const name of ["Widget.vue", "card.css"]) assert.deepEqual(await lintFile(`plugins/p/frontend/ui/${name}`), rejected, options);
      }
    });

    it("judges every file when the package declares no entry", async () => {
      mount({ page: "import './card.css'" });
      write("plugins/p/package.json", "{}");
      assert.deepEqual(await lintFile("plugins/p/frontend/ui/card.css"), rejected);
    });
  });

  it("leaves a plugin outside the chrome alone", async () => {
    assert.deepEqual(await lint("plugins/notes/frontend/a.css", "a { --h: 2rem; font-size: var(--numen-text-1); }"), []);
  });

  it("finds a token that follows a scale through a rem length or another such token", () => {
    const values = new Map([
      ["--numen-a", ["0.5rem"]],
      ["--numen-b", ["calc(var(--numen-a) / 2)"]],
      ["--numen-c", ["16px"]],
      ["--numen-d", ["var(--numen-c)"]],
      ["--numen-e", ["calc(0.8125rem * var(--numen-text-scale))"]],
    ]);
    const scaled = findScaledTokens(values);
    assert.deepEqual(["--numen-a", "--numen-b", "--numen-c", "--numen-d", "--numen-e"].map((one) => scaled.has(one)), [true, true, false, false, true]);
  });
});

describe("the token files", () => {
  it("are the stylesheets in a tokens directory", () => {
    assert.ok(isTokenFile("libs/ui/components/src/shared/tokens/tokens.css"));
    assert.equal(isTokenFile("libs/ui/components/src/tokens.css"), false);
    assert.equal(isTokenFile("libs/ui/components/src/tokens/index.ts"), false);
  });
  it("declare the custom properties with the token prefix", () => {
    assert.deepEqual([...readDeclaredTokens(":root { --numen-ink: #000; --local: 1px; }\n.a { --numen-rule: #111; }")], ["--numen-ink", "--numen-rule"]);
  });
  it("of this repository declare the tokens the components use", () => {
    const declared = readDeclaredTokens(fs.readFileSync(path.join(REPO_ROOT, "libs/ui/components/src/shared/tokens/tokens.css"), "utf8"));
    assert.ok(declared.has("--numen-ink"));
  });
});

describe("the color of the title bar", () => {
  it("fails a stylesheet that only reads or comments the token, and passes one that declares it", () => {
    const sheets = [
      { file: "themes/lamp.css", text: ":root { --numen-titlebar: #111; }" },
      { file: "themes/wick.css", text: ":root { /* --numen-titlebar: #111; */ --numen-ink: var(--numen-titlebar); }" },
    ];
    assert.deepEqual(findSheetsWithoutTitleBar(sheets), [{ file: "themes/wick.css", line: 1, symbol: "does not declare --numen-titlebar" }]);
  });
});

import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { after, describe, it } from "node:test";
import { Linter } from "eslint";
import tseslint from "typescript-eslint";
import vueParser from "vue-eslint-parser";
import { numenPlugin as numen } from "./base-eslint.mjs";

/** The message ids and lines a rule reports in a component source. */
function findRawComponentReports(rule, source, options = []) {
  const ruleEntry = options.length > 0 ? ["error", ...options] : "error";
  const config = [
    {
      files: ["**/*.vue"],
      plugins: { numen },
      languageOptions: { parser: vueParser, parserOptions: { parser: tseslint.parser, sourceType: "module" } },
      rules: { [`numen/${rule}`]: ruleEntry },
    },
  ];
  return new Linter().verify(source, config, { filename: "src/Part.vue" }).map((message) => `${message.line} ${message.messageId ?? message.message}`);
}

/** The message ids and lines a rule reports in a component. */
function findComponentReports(rule, script, template = "<div />") {
  const source = `<script setup lang="ts">\n${script}\n</script>\n\n<template>\n${template}\n</template>\n`;
  return findRawComponentReports(rule, source);
}

describe("the script order rule", () => {
  it("passes statements in the order of props, state, hooks, handlers, helpers, with or without banners", () => {
    const script = [
      "import { ref, watch } from 'vue'",
      "const props = defineProps<{ a: string }>()",
      "const emit = defineEmits<{ done: [] }>()",
      "const count = ref(0)",
      "watch(count, () => emit('done'))",
      "function onSave() { count.value++ }",
      "const format = (n: number) => String(n)",
      "function pad(n: number) { return format(n) + props.a }",
    ].join("\n");
    assert.deepEqual(findComponentReports("vue-script-sections", script), []);
  });

  it("fails a statement that comes after one of a later section, whatever comments it carries", () => {
    const script = [
      "import { ref, onMounted } from 'vue'",
      "function onSave() { return 1 }",
      "const count = ref(0)",
      "onMounted(() => count.value++)",
      "const props = defineProps<{ a: string }>()",
      "function format() { return 1 }",
      "const other = ref(1)",
    ].join("\n");
    assert.deepEqual(findComponentReports("vue-script-sections", script), ["4 outOfOrder", "5 outOfOrder", "6 outOfOrder", "8 outOfOrder"]);
  });

  it("does not demand a banner of a long script", () => {
    const script = Array.from({ length: 60 }, (_, i) => `const value${i} = ref(${i})`).join("\n");
    assert.deepEqual(findComponentReports("vue-script-sections", `import { ref } from 'vue'\n${script}`), []);
  });
});

describe("the handler naming rule", () => {
  it("fails a function the template binds to an event unless it is named on<Action>", () => {
    const script = ["function toggle() { return 1 }", "function onClose() { return 2 }", "const select = () => 3"].join("\n");
    const template = '  <button @click="toggle" @keydown="onClose" @input="select($event)">x</button>';
    assert.deepEqual(findComponentReports("handler-naming", script, template), ["2 invalidHandlerName", "4 invalidHandlerName"]);
  });

  it("fails a handle prefix on any function of the script, bound or not", () => {
    const script = "function handleClick() { return 1 }\nconst handleOther = () => 2";
    assert.deepEqual(findComponentReports("handler-naming", script), ["2 forbiddenHandlePrefix", "3 forbiddenHandlePrefix"]);
  });

  it("passes a helper the template calls in an expression and a function the template does not bind", () => {
    const script = "function format() { return 1 }";
    assert.deepEqual(findComponentReports("handler-naming", script, '  <p :title="format()" />'), []);
  });
});

/** The slice reports for a test file at a path. */
function findMockReports(source, filename) {
  const config = [{ files: ["**/*.ts"], plugins: { numen }, languageOptions: { parser: tseslint.parser }, rules: { "numen/no-mock-of-subject-slice": "error" } }];
  return new Linter({ cwd: "/repo" }).verify(source, config, { filename }).map((message) => `${message.line} ${message.messageId ?? message.message}`);
}

describe("the mock of the subject slice rule", () => {
  it("fails vi.mock of a module in the slice of the test, by relative path and by alias", () => {
    const file = "/repo/apps/w/src/entities/tab/model/open.test.ts";
    assert.deepEqual(findMockReports("vi.mock('../api/saved', () => ({}))", file), ["1 mocksOwnSlice"]);
    assert.deepEqual(findMockReports("vi.mock('@/entities/tab/lib/x', () => ({}))", file), ["1 mocksOwnSlice"]);
    assert.deepEqual(findMockReports("vi.doMock('./x', () => ({}))", file), ["1 mocksOwnSlice"]);
  });

  it("passes vi.mock of another slice, another layer and a package", () => {
    const file = "/repo/apps/w/src/entities/tab/model/open.test.ts";
    assert.deepEqual(findMockReports("vi.mock('@/entities/note', () => ({}))", file), []);
    assert.deepEqual(findMockReports("vi.mock('@/shared/notices/messages', () => ({}))", file), []);
    assert.deepEqual(findMockReports("vi.mock('@capacitor/core', () => ({}))", file), []);
  });

  it("reads the first folder under frontend as the slice of a plugin", () => {
    const file = "/repo/plugins/p/frontend/ui/Tab.test.ts";
    assert.deepEqual(findMockReports("vi.mock('./Other.vue', () => ({}))", file), ["1 mocksOwnSlice"]);
    assert.deepEqual(findMockReports("vi.mock('../model/useReader', () => ({}))", file), []);
  });

  it("fails vi.spyOn on a module or value from the slice of the test, and passes a spy on a fake port or another slice", () => {
    const file = "/repo/apps/w/src/app/window/windowSettings.test.ts";
    const violating = [
      "import { createWindowSettingsPart } from './windowSettings'",
      "const create = () => ({ settings: createWindowSettingsPart() })",
      "const { settings } = create()",
      "vi.spyOn(settings.rest, 'start')",
    ].join("\n");
    assert.deepEqual(findMockReports(violating, file), ["4 spiesOnOwnSlice"]);

    const passing = [
      "import { createTestTabs } from '@/testing/tabs'",
      "const windowTabs = createTestTabs()",
      "vi.spyOn(windowTabs.groups, 'closeTabsOfPlugin')",
    ].join("\n");
    assert.deepEqual(findMockReports(passing, file), []);

    const recursive = [
      "function build(depth) { if (depth > 0) return build(depth - 1); return { run() {} } }",
      "const stub = build(1)",
      "vi.spyOn(stub, 'run')",
    ].join("\n");
    assert.deepEqual(findMockReports(recursive, file), []);
  });
});

/** The lines the style assertions of a test report. */
function findStyleReports(source) {
  const config = [{ files: ["**/*.ts"], plugins: { numen }, languageOptions: { parser: tseslint.parser }, rules: { "numen/no-style-declaration-read": "error" } }];
  return new Linter().verify(source, config, { filename: "a.test.ts" }).map((message) => message.line);
}

describe("the style assertion rule", () => {
  it("fails toHaveStyle, getAttribute('style') and expect of a style property", () => {
    const source = ["expect(el).toHaveStyle('a: b')", "const s = el.getAttribute('style')", "expect(props?.style).toBe(x)", "expect(el.getAttribute('class')).toBe('a')"].join("\n");
    assert.deepEqual(findStyleReports(source), [1, 2, 3]);
  });
});

describe("the max script lines rule", () => {
  it("counts executable code lines across all script blocks of a component", () => {
    const secondBlockOver = [
      '<script lang="ts">',
      "export interface Props { a: string }",
      "</script>",
      '<script setup lang="ts">',
      "const a = 1",
      "const b = 2",
      "const c = 3",
      "const d = 4",
      "</script>",
      "<template><div /></template>",
    ].join("\n");
    assert.equal(findRawComponentReports("max-script-lines", secondBlockOver, [{ max: 3 }]).length, 1);

    const combinedOver = [
      '<script lang="ts">',
      "const a = 1",
      "const b = 2",
      "</script>",
      '<script setup lang="ts">',
      "const c = 3",
      "const d = 4",
      "</script>",
      "<template><div /></template>",
    ].join("\n");
    assert.equal(findRawComponentReports("max-script-lines", combinedOver, [{ max: 3 }]).length, 1);

    const withinLimit = [
      '<script lang="ts">',
      "const a = 1",
      "</script>",
      '<script setup lang="ts">',
      "const b = 2",
      "const c = 3",
      "</script>",
      "<template><div /></template>",
    ].join("\n");
    assert.deepEqual(findRawComponentReports("max-script-lines", withinLimit, [{ max: 3 }]), []);
  });
});

describe("the boolean prop naming rule", () => {
  it("fails a boolean prop declared in an interface or type alias passed to defineProps", () => {
    const withInterface = [
      "interface Props { open: boolean; isReady: boolean }",
      "defineProps<Props>()",
    ].join("\n");
    assert.deepEqual(findComponentReports("boolean-prop-naming", withInterface), ["3 invalidBooleanPrefix"]);

    const withAlias = [
      "type Props = { active?: boolean; hasError: boolean }",
      "defineProps<Props>()",
    ].join("\n");
    assert.deepEqual(findComponentReports("boolean-prop-naming", withAlias), ["3 invalidBooleanPrefix"]);
  });

  const project = fs.mkdtempSync(path.join(os.tmpdir(), "lint-layers-boolean-props-"));
  fs.writeFileSync(
    path.join(project, "tsconfig.json"),
    JSON.stringify({ compilerOptions: { lib: ["ES2022", "DOM"], strict: true, target: "ES2022", module: "ESNext", skipLibCheck: true }, include: ["*.ts", "*.vue"] }),
  );
  after(() => fs.rmSync(project, { recursive: true, force: true }));

  it("fails a boolean prop in an imported Props type and ignores props from declaration files", () => {
    fs.writeFileSync(path.join(project, "external.d.ts"), "export interface PrimitiveProps { asChild?: boolean }\n");
    fs.writeFileSync(path.join(project, "part.types.ts"), "export interface Props { open?: boolean; isReady: boolean; modelValue?: boolean }\n");
    const vueFile = path.join(project, "Part.vue");
    const source = `<script setup lang="ts">\nimport type { PrimitiveProps } from './external'\nimport type { Props } from './part.types'\ndefineProps<PrimitiveProps & Props>()\n</script>\n<template><div /></template>\n`;
    fs.writeFileSync(vueFile, source);
    const config = [
      {
        files: ["**/*.vue"],
        plugins: { numen },
        languageOptions: {
          parser: vueParser,
          parserOptions: {
            parser: tseslint.parser,
            projectService: true,
            tsconfigRootDir: project,
            extraFileExtensions: [".vue"],
          },
        },
        rules: { "numen/boolean-prop-naming": "error" },
      },
    ];
    const reports = new Linter({ cwd: project }).verify(source, config, { filename: vueFile }).map((message) => `${message.line} ${message.messageId ?? message.message}`);
    assert.deepEqual(reports, ["4 invalidBooleanPrefix"]);
  });
});

describe("the max inline props rule", () => {
  const sevenFields = "a: string; b: string; c: string; d: string; e: string; f: string; g: string";

  it("fails an inline type, a local interface and a local type alias with more than six fields", () => {
    assert.deepEqual(findComponentReports("max-inline-props", `defineProps<{ ${sevenFields} }>()`), ["2 tooManyProps"]);
    assert.deepEqual(findComponentReports("max-inline-props", `interface Props { ${sevenFields} }\ndefineProps<Props>()`), ["3 tooManyProps"]);
    assert.deepEqual(findComponentReports("max-inline-props", `type Props = { ${sevenFields} }\ndefineProps<Props>()`), ["3 tooManyProps"]);
  });

  it("passes an imported Props type and a local interface within the limit", () => {
    assert.deepEqual(findComponentReports("max-inline-props", "import type { Props } from './part.types'\ndefineProps<Props>()"), []);
    assert.deepEqual(findComponentReports("max-inline-props", "interface Props { a: string; b: string }\ndefineProps<Props>()"), []);
  });
});

describe("the thin computed rule", () => {
  it("fails a writable computed getter or setter that exceeds the statement limit, loops or sorts", () => {
    const script = [
      "import { computed } from 'vue'",
      "const items = computed({",
      "  get() {",
      "    const a = 1",
      "    const b = 2",
      "    const c = 3",
      "    return a + b + c",
      "  },",
      "  set: (list: number[]) => {",
      "    list.sort()",
      "  },",
      "})",
    ].join("\n");
    assert.deepEqual(findComponentReports("thin-computed", script), ["4 tooManyStatements", "11 forbiddenTransform"]);
  });

  it("passes a thin writable computed", () => {
    const script = [
      "import { computed, ref } from 'vue'",
      "const raw = ref('')",
      "const value = computed({",
      "  get: () => raw.value,",
      "  set(next: string) { raw.value = next },",
      "})",
    ].join("\n");
    assert.deepEqual(findComponentReports("thin-computed", script), []);
  });
});

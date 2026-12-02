import fs from "node:fs";
import path from "node:path";
import { parse as parseVue } from "@vue/compiler-sfc";
import ts from "typescript";
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from "../../../lib/graph.mjs";
import { isNotShipped } from "../frontend-graph/check.mjs";

const SDK = "@numen/plugin-sdk";

/** The types of the SDK that hand a model or a view the whole host. */
export const HOST_TYPES = new Set(["HostServices", "PluginContext"]);

const FRONTEND_FILE = /^plugins\/[^/]+\/frontend\/.+\.(ts|vue)$/;

/** Whether a shipped file of a plugin frontend lies under a `model` or `ui` folder. */
export function isModelOrUiFile(file) {
  if (!FRONTEND_FILE.test(file) || isNotShipped(file)) return false;
  const folders = path.posix.dirname(file).split("/").slice(3);
  return folders.includes("model") || folders.includes("ui");
}

const isSdk = (specifier) => specifier === SDK || specifier.startsWith(`${SDK}/`);

const readScripts = (file, text) => {
  if (!file.endsWith(".vue")) return [{ file, text, lineOffset: 0 }];
  const { descriptor } = parseVue(text, { filename: file });
  return [descriptor.script, descriptor.scriptSetup]
    .filter(Boolean)
    .map((block) => ({ file: file.replace(/\.vue$/, ".ts"), text: block.content, lineOffset: block.loc.start.line - 1 }));
};

/**
 * The references to `HostServices` or `PluginContext` of the SDK in one script: a named import or re-export (by the
 * imported name, so a rename is followed), a member of a namespace import, and `import("@numen/plugin-sdk").T`.
 * A name derived from the import (`Pick<HostServices, 'ui'>`, `typeof`, a type alias) needs the import and is found
 * at the import.
 */
function findReferences({ file, text, lineOffset }) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const found = [];
  const namespaces = new Set();
  const add = (node, name) => {
    found.push({ file, line: source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1 + lineOffset, symbol: `references ${name} of ${SDK}` });
  };
  const visit = (node) => {
    if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier) && isSdk(node.moduleSpecifier.text)) {
      const bindings = node.importClause?.namedBindings;
      if (bindings && ts.isNamespaceImport(bindings)) namespaces.add(bindings.name.text);
      if (bindings && ts.isNamedImports(bindings)) {
        for (const one of bindings.elements) if (HOST_TYPES.has((one.propertyName ?? one.name).text)) add(one, (one.propertyName ?? one.name).text);
      }
    } else if (ts.isExportDeclaration(node) && node.moduleSpecifier && ts.isStringLiteral(node.moduleSpecifier) && isSdk(node.moduleSpecifier.text)) {
      if (node.exportClause && ts.isNamedExports(node.exportClause)) {
        for (const one of node.exportClause.elements) if (HOST_TYPES.has((one.propertyName ?? one.name).text)) add(one, (one.propertyName ?? one.name).text);
      }
    } else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument) && ts.isStringLiteral(node.argument.literal) && isSdk(node.argument.literal.text)) {
      if (node.qualifier && HOST_TYPES.has(ts.isIdentifier(node.qualifier) ? node.qualifier.text : node.qualifier.left.getText(source))) add(node, node.qualifier.getText(source));
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  const visitMembers = (node) => {
    if (ts.isQualifiedName(node) && ts.isIdentifier(node.left) && namespaces.has(node.left.text) && HOST_TYPES.has(node.right.text)) add(node, node.right.text);
    if (ts.isPropertyAccessExpression(node) && ts.isIdentifier(node.expression) && namespaces.has(node.expression.text) && HOST_TYPES.has(node.name.text)) add(node, node.name.text);
    ts.forEachChild(node, visitMembers);
  };
  if (namespaces.size > 0) visitMembers(source);
  return found;
}

/**
 * Lists every reference to `HostServices` or `PluginContext` of `@numen/plugin-sdk` in a shipped file under a `model`
 * or `ui` folder of a plugin frontend. The entry and `api` files, and every other file, may name them.
 *
 * @param {Array<{ file: string, text: string }>} files Tracked files with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findHostTypesInModels(files) {
  const scoped = files.filter(({ file }) => isModelOrUiFile(file));
  const findings = scoped.flatMap(({ file, text }) => readScripts(file, text).flatMap(findReferences));
  return { findings, read: scoped.length };
}

export function verifyModelsTakeNoHostServices() {
  const files = listTrackedFiles()
    .filter(isModelOrUiFile)
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8") }));
  const { findings, read } = findHostTypesInModels(files);
  requireMatches("Source files under model and ui of plugin frontends", read);
  failOnFindings("A model or ui file of a plugin frontend references HostServices or PluginContext; it takes the narrow type it needs (SlotHost, LogHost) or a port of its own", findings);
}

export const FRONTEND_HOST_TYPES_VERIFIERS = [
  {
    id: "models-take-no-host-services",
    scope: "plugins",
    module: "boundary",
    name: "No model or ui File of a Plugin Frontend References HostServices or PluginContext of @numen/plugin-sdk",
    run: verifyModelsTakeNoHostServices,
  },
];

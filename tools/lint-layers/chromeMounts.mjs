/**
 * What a plugin mounts in a slot of a bar, read from its manifest and its frontend entry: the views
 * the manifest places in the bar, the modules their components come from, and everything those modules import.
 */
import fs from "node:fs";
import path from "node:path";
import { parse as parseVue } from "@vue/compiler-sfc";
import postcss from "postcss";
import valueParser from "postcss-value-parser";
import ts from "typescript";

const RESOLVER_OPTIONS = { moduleResolution: ts.ModuleResolutionKind.Bundler, allowImportingTsExtensions: true };

/** The ids of the views the manifest of the plugin places in a slot of one of the bars, or in a slot below one. */
export function readChromeViews(dir, bars) {
  let slots = [];
  try {
    slots = JSON.parse(fs.readFileSync(path.join(dir, "manifest.json"), "utf8")).contributes?.slots ?? [];
  } catch {
    return new Set();
  }
  const views = slots.filter((one) => one.view && bars.some((bar) => one.slot === bar || one.slot?.startsWith(`${bar}.`)));
  return new Set(views.map((one) => one.view));
}

function resolveModule(from, specifier) {
  if (!specifier.startsWith(".")) return undefined;
  const exact = path.resolve(path.dirname(from), specifier);
  if (fs.statSync(exact, { throwIfNoEntry: false })?.isFile()) return exact;
  return ts.resolveModuleName(specifier, from, RESOLVER_OPTIONS, ts.sys).resolvedModule?.resolvedFileName;
}

function parseScript(file, text) {
  return ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
}

/** Whether the specifier names a resource outside the plugin (`http:`, `data:`, `//host/...`), not a file. */
function isExternalUrl(specifier) {
  return specifier.startsWith("//") || URL.canParse(specifier);
}

/** A stylesheet reference resolves against the importing file first, a bare name included, as CSS does; a module request is the fallback. */
function resolveStylesheet(from, specifier) {
  if (isExternalUrl(specifier)) return undefined;
  const exact = path.resolve(path.dirname(from), specifier);
  if (fs.statSync(exact, { throwIfNoEntry: false })?.isFile()) return exact;
  return ts.resolveModuleName(specifier, from, RESOLVER_OPTIONS, ts.sys).resolvedModule?.resolvedFileName;
}

/** The files a stylesheet, a component or a module imports, as the paths they resolve to. */
function readImports(file) {
  let text;
  try {
    text = fs.readFileSync(file, "utf8");
  } catch {
    return [];
  }
  const specifiers = [];
  const stylesheets = [];
  const readCss = (css) => {
    postcss.parse(css).walkAtRules("import", (rule) => {
      const [first] = valueParser(rule.params).nodes;
      if (first?.type === "string") stylesheets.push(first.value);
      else if (first?.type === "function" && first.value === "url" && first.nodes[0]) stylesheets.push(first.nodes[0].value);
    });
  };
  const readScript = (code) => {
    const visit = (node) => {
      if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier && ts.isStringLiteral(node.moduleSpecifier)) {
        specifiers.push(node.moduleSpecifier.text);
      } else if (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword && node.arguments[0] && ts.isStringLiteralLike(node.arguments[0])) {
        specifiers.push(node.arguments[0].text);
      }
      ts.forEachChild(node, visit);
    };
    visit(parseScript(file, code));
  };
  try {
    if (file.endsWith(".css")) readCss(text);
    else if (file.endsWith(".vue")) {
      const { descriptor } = parseVue(text, { filename: file });
      for (const block of [descriptor.script, descriptor.scriptSetup]) if (block) readScript(block.content);
      for (const block of descriptor.styles) {
        if (block.src) stylesheets.push(block.src);
        else readCss(block.content);
      }
    } else readScript(text);
  } catch {
    return [];
  }
  return [...specifiers.map((one) => resolveModule(file, one)), ...stylesheets.map((one) => resolveStylesheet(file, one))].filter(Boolean);
}

/** The given modules and every module they import, directly or through other modules. */
function getImportClosure(roots) {
  const seen = new Set();
  const queue = [...roots];
  while (queue.length > 0) {
    const file = queue.pop();
    if (seen.has(file)) continue;
    seen.add(file);
    queue.push(...readImports(file));
  }
  return seen;
}

function readStringValue(node, source) {
  if (ts.isStringLiteralLike(node)) return node.text;
  if (!ts.isIdentifier(node)) return undefined;
  for (const statement of source.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const declaration of statement.declarationList.declarations) {
      if (ts.isIdentifier(declaration.name) && declaration.name.text === node.text && declaration.initializer && ts.isStringLiteralLike(declaration.initializer)) {
        return declaration.initializer.text;
      }
    }
  }
  return undefined;
}

/**
 * Every name the module binds itself, at any depth and not by import. A variable declared with an initializer
 * lists it; a parameter, a function, a class, a destructured name and a variable without one cannot be followed.
 */
function readBindings(source) {
  const bindings = new Map();
  const entryOf = (name) => {
    if (!bindings.has(name)) bindings.set(name, { initializers: [], isOpaque: false });
    return bindings.get(name);
  };
  const addOpaque = (name) => {
    if (ts.isIdentifier(name)) entryOf(name.text).isOpaque = true;
    else if (ts.isObjectBindingPattern(name) || ts.isArrayBindingPattern(name)) {
      for (const element of name.elements) if (ts.isBindingElement(element)) addOpaque(element.name);
    }
  };
  const visit = (node) => {
    if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.initializer) entryOf(node.name.text).initializers.push(node.initializer);
    else if ((ts.isVariableDeclaration(node) || ts.isParameter(node) || ts.isFunctionLike(node) || ts.isClassLike(node)) && node.name) addOpaque(node.name);
    ts.forEachChild(node, visit);
  };
  visit(source);
  return bindings;
}

/** The modules the entry imports by name, and the stylesheets it imports for their effect. */
function readEntryImports(entry, source) {
  const modules = new Map();
  const stylesheets = [];
  for (const statement of source.statements) {
    if (!ts.isImportDeclaration(statement) || !ts.isStringLiteral(statement.moduleSpecifier)) continue;
    const target = resolveModule(entry, statement.moduleSpecifier.text);
    if (!target) continue;
    const { name, namedBindings } = statement.importClause ?? {};
    if (!statement.importClause && target.endsWith(".css")) stylesheets.push(target);
    if (name) modules.set(name.text, target);
    if (namedBindings && ts.isNamedImports(namedBindings)) for (const element of namedBindings.elements) modules.set(element.name.text, target);
    if (namedBindings && ts.isNamespaceImport(namedBindings)) modules.set(namedBindings.name.text, target);
  }
  return { modules, stylesheets };
}

/** The `register.addSlotView({ id, component })` calls of the entry: the id, or undefined where it cannot be read, and the modules the component expression names, and whether it names a binding of the entry that cannot be followed to an import. */
function readSlotViews(source, bindings, modules) {
  const found = [];
  const visit = (node) => {
    const callee = ts.isCallExpression(node) ? node.expression : undefined;
    if (callee && ts.isPropertyAccessExpression(callee) && callee.name.text === "addSlotView" && ts.isPropertyAccessExpression(callee.expression) && callee.expression.name.text === "register") {
      const options = node.arguments[0];
      const properties = new Map();
      let isOverridable = !options || !ts.isObjectLiteralExpression(options);
      if (options && ts.isObjectLiteralExpression(options)) {
        for (const property of options.properties) {
          if (ts.isPropertyAssignment(property) && ts.isIdentifier(property.name)) properties.set(property.name.text, property.initializer);
          else if (ts.isShorthandPropertyAssignment(property)) properties.set(property.name.text, property.name);
          else isOverridable = true;
        }
      }
      const names = [];
      const seen = new Set();
      let isOpaque = isOverridable || !properties.has("component");
      const collect = (child) => {
        if (ts.isIdentifier(child)) {
          names.push(child.text);
          const binding = bindings.get(child.text);
          if (binding?.isOpaque) isOpaque = true;
          if (binding && !seen.has(child.text)) {
            seen.add(child.text);
            for (const initializer of binding.initializers) collect(initializer);
          }
        }
        ts.forEachChild(child, collect);
      };
      if (properties.has("component")) collect(properties.get("component"));
      found.push({
        id: !isOverridable && properties.has("id") ? readStringValue(properties.get("id"), source) : undefined,
        modules: names.map((name) => modules.get(name)).filter(Boolean),
        isOpaque,
      });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

/**
 * The files of the plugin that no view of a bar mounts: imported, directly or through other modules, by the frontend entry
 * and not by the component of a view the manifest places in a bar nor by a stylesheet the entry imports for itself.
 * Empty when the entry is not declared as `main` of the `package.json` of the plugin, or does not register
 * each view of a bar with a component imported from the plugin.
 */
export function readUnmountedFiles(dir, views) {
  let main;
  try {
    main = JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8")).main;
  } catch {
    return new Set();
  }
  const entry = typeof main === "string" ? path.resolve(dir, main) : undefined;
  if (!entry || !fs.statSync(entry, { throwIfNoEntry: false })?.isFile()) return new Set();
  const source = parseScript(entry, fs.readFileSync(entry, "utf8"));
  const { modules, stylesheets } = readEntryImports(entry, source);
  const slotViews = readSlotViews(source, readBindings(source), modules);
  const chromeRegistrations = slotViews.filter((one) => one.id === undefined || views.has(one.id));
  const isFollowable = chromeRegistrations.every((one) => !one.isOpaque && one.modules.length > 0) && [...views].every((view) => slotViews.some((one) => one.id === view));
  if (!isFollowable) return new Set();
  const mounted = getImportClosure([...stylesheets, ...chromeRegistrations.flatMap((one) => one.modules)]);
  return new Set([...getImportClosure([...modules.values()])].filter((file) => !mounted.has(file)));
}

import { runTool } from "../../../../shared/tools.mjs";
import fs from "node:fs";
import path from "node:path";
import stylelint from "stylelint";
import { readDeclaredTokens } from "../../../../lint-layers/stylelint-plugin.mjs";
import { REPO_ROOT, failOnFindings, requireMatches } from "../../../lib/graph.mjs";

/** The stylelint configuration of the repository. */
const STYLE_CONFIG = path.join(REPO_ROOT, "stylelint.config.mjs");

/** The findings of a stylelint report: every warning, and every option the configuration gets wrong. */
function readStyleFindings(report, root = REPO_ROOT) {
  return report.results.flatMap((result) => {
    const file = path.relative(root, result.source ?? "");
    return [
      ...result.warnings.map(({ line, text }) => ({ file, line, symbol: text })),
      ...(result.invalidOptionWarnings ?? []).map(({ text }) => ({ file, line: 1, symbol: text })),
      ...(result.parseErrors ?? []).map(({ line, text }) => ({ file, line, symbol: text })),
    ];
  });
}

/** The tracked stylesheets and components of the repository. */
function listStyleFiles() {
  const listed = runTool("git", ["ls-files", "-z", "--", "*.css", "*.vue"], { cwd: REPO_ROOT, encoding: "utf8", maxBuffer: 1 << 28 });
  return (listed.stdout || "").split("\0").filter(Boolean);
}

/** The report of stylelint run from the repository root: the plugin finds the token files below the working directory. */
async function lintInRoot(files) {
  const previous = process.cwd();
  process.chdir(REPO_ROOT);
  try {
    return await stylelint.lint({ files: files.map((file) => path.join(REPO_ROOT, file)), configFile: STYLE_CONFIG, cwd: REPO_ROOT });
  } finally {
    process.chdir(previous);
  }
}

export async function verifyStyles() {
  const files = listStyleFiles();
  requireMatches("stylesheets and components read", files.length);
  const report = await lintInRoot(files);
  failOnFindings("stylelint rejects a style", readStyleFindings(report));
}

const TITLE_BAR_TOKEN = "--numen-titlebar";
const DEFAULT_TOKENS_FILE = "libs/ui/components/src/shared/tokens/tokens.css";
const THEMES_DIR = "plugins/themes-presets/themes/";

/** The stylesheets that do not declare the color of the title bar. */
export function findSheetsWithoutTitleBar(sheets) {
  return sheets
    .filter(({ text }) => !readDeclaredTokens(text).has(TITLE_BAR_TOKEN))
    .map(({ file }) => ({ file, line: 1, symbol: `does not declare ${TITLE_BAR_TOKEN}` }));
}

export function verifyThemesDeclareTheTitleBar() {
  const themes = listStyleFiles().filter((file) => file.startsWith(THEMES_DIR) && file.endsWith(".css"));
  requireMatches("Themes", themes.length);
  const sheets = [DEFAULT_TOKENS_FILE, ...themes].map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), "utf8") }));
  failOnFindings("The default tokens or a theme declare no color of the title bar", findSheetsWithoutTitleBar(sheets));
}

export const STYLE_VERIFIERS = [
  {
    id: "styles-use-tokens",
    scope: "libs",
    module: "ui",
    name: "Styles Use Declared Tokens (stylelint: no color literal or --numen- declaration outside token and theme files, no var() fallback, no undeclared --numen- token, no length on a property, no number on a font weight, a line height or a letter spacing)",
    run: verifyStyles,
  },
  {
    id: "themes-declare-title-bar",
    scope: "plugins",
    module: "ui",
    name: "The Default Tokens and Every Theme Declare the Color of the Title Bar",
    run: verifyThemesDeclareTheTitleBar,
  },
];

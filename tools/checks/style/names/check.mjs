#!/usr/bin/env node
import fs from 'node:fs'
import path from 'node:path'
import { PHRASE_RULES } from './rules.mjs'
import { scanFile } from './scanner.mjs'
import {
  getAddedLines,
  getChangedFiles,
  getGitDir,
  getGitIgnoredDirs,
  getMergeBase,
  getRealGitDir,
  getStagedFiles,
  isIgnoredDir,
  isOnAddedLine,
  walk,
} from './git.mjs'

const args = process.argv.slice(2)

let rootDir = ''
let isStagedOnly = false
let isJsonOutput = false
let isSummaryOnly = false
let isCheckMode = false
let filterCategory = ''
let filterWord = ''
let filterLang = 'all' // all | ts | go
let jsonOutPath = ''
let isFixMode = false
let isStrictMode = false
let isAddedOnly = false
let addedBaseRef = ''
let changedSinceRef = ''

for (let i = 0; i < args.length; i++) {
  const arg = args[i]
  if (arg === '--help' || arg === '-h') {
    printHelp()
    process.exit(0)
  } else if (arg === '--staged') {
    isStagedOnly = true
  } else if (arg === '--fix') {
    isFixMode = true
  } else if (arg === '--json') {
    isJsonOutput = true
    if (args[i + 1] && !args[i + 1].startsWith('-')) {
      jsonOutPath = args[++i]
    }
  } else if (arg === '--summary') {
    isSummaryOnly = true
  } else if (arg === '--added-only') {
    isAddedOnly = true
    if (
      args[i + 1] &&
      !args[i + 1].startsWith('-') &&
      !path.isAbsolute(args[i + 1]) &&
      args[i + 1] !== '.'
    )
      addedBaseRef = args[++i]
  } else if (arg === '--changed-since') {
    changedSinceRef = args[++i] || ''
    if (!changedSinceRef) {
      console.error('--changed-since needs a git ref')
      process.exit(2)
    }
  } else if (arg === '--strict') {
    isStrictMode = true
  } else if (arg === '--check') {
    isCheckMode = true
  } else if (arg === '--lang') {
    filterLang = (args[++i] || 'all').toLowerCase()
  } else if (arg === '--category') {
    filterCategory = args[++i] || ''
  } else if (arg === '--word') {
    filterWord = args[++i] || ''
  } else if (!arg.startsWith('-') && !rootDir) {
    rootDir = path.resolve(arg)
  }
}

if (!rootDir) {
  rootDir = path.resolve(import.meta.dirname, '../../../..')
}

function printHelp() {
  console.log(`
Comprehensive Narrative & Slop Scanner (lint.narrative)
Detects narrative prose, 3rd-person function names,
and narrative prose across Frontend (TS/Vue) & Backend (Go).

Usage:
  node tools/checks/style/names/check.mjs [path] [options]

Options:
  --staged              Scan only files currently staged in git
  --lang <ts|go|all>    Filter by language: ts (TS/Vue/JS) or go (Go backend) (default: all)
  --json [path]         Output full findings as JSON (default: narrative-report.json)
  --summary             Output only summary counts and top-offending files
  --added-only [ref]    Count advisory findings only on lines added in the staged diff (with --staged)
                        or against <ref> (default HEAD)
  --changed-since <ref> Scan only the files changed since the merge base of <ref> and HEAD; the phrase
                        rules (phrases) count on the lines added since that merge base
  --check               Exit with code 1 if any findings exist (for CI / pre-commit)
  --strict              Count advisory prose rules (rationale, actor, narrative-verb, poetic-noun,
                        filler, long-test-name) as findings, so --check fails on them
  --category <name>     Filter by category:
                          third-person | bare-state-name | function-names | tests | comments |
                          test-assertions | async | ui-words |
                          prose (Markdown) | ui-strings (strings, manifest.json) | advisory |
                          phrases (test titles and comments)
  --word <name>         Filter findings by specific word (e.g. --word beside, --word refusal)
  --help, -h            Show this help message
`)
}

const findings = {
  thirdPersonFunctions: [],
  bareStateFunctions: [],
  functionNames: [],
  narrativeTestTitles: [],
  anglishComments: [],
  narrativeTestAssertions: [],
  anthropomorphicAsync: [],
  uiWords: [],
  proseDocs: [],
  uiStrings: [],
}

const advisory = {
  rationale: [],
  actor: [],
  'narrative-verb': [],
  'poetic-noun': [],
  filler: [],
  'error-prose': [],
  'long-test-name': [],
}

// Findings of category 24. They count only on added lines, under --staged or --changed-since.
let narrativePhrases = []

const isPhraseDiffMode = isStagedOnly || Boolean(changedSinceRef)
const filterCategories = filterCategory
  ? new Set(filterCategory.split(',').map((s) => s.trim()))
  : null
const shouldCheckCategory = (cat) => !filterCategories || filterCategories.has(cat)

const ctx = {
  rootDir,
  filterLang,
  filterWord,
  isFixMode,
  findings,
  advisory,
  narrativePhrases,
  nameState: { inInterface: false, inTypeBlock: false },
  stats: { frontendTotal: 0, backendTotal: 0 },
  totalScannedFiles: 0,
  shouldCheckCategory,
}

const gitIgnoredDirs = getGitIgnoredDirs(rootDir)
const changedSinceBase = changedSinceRef ? getMergeBase(rootDir, changedSinceRef) : ''

if (changedSinceBase) {
  const real = getRealGitDir(rootDir)
  for (const file of getChangedFiles(rootDir, changedSinceBase)) {
    const dirs = path.relative(real, path.dirname(file)).split(path.sep)
    if (dirs.some((name) => name && isIgnoredDir(name))) continue
    if (fs.existsSync(file)) scanFile(path.join(getGitDir(rootDir), path.relative(real, file)), ctx)
  }
} else if (isStagedOnly) {
  for (const file of getStagedFiles(rootDir)) {
    const dirs = path.relative(rootDir, path.dirname(file)).split(path.sep)
    if (dirs.some((name) => name && isIgnoredDir(name))) continue
    if (fs.existsSync(file)) scanFile(file, ctx)
  }
} else if (fs.existsSync(rootDir) && fs.statSync(rootDir).isFile()) {
  scanFile(rootDir, ctx)
} else {
  walk(rootDir, gitIgnoredDirs, (file) => scanFile(file, ctx))
}

if (isAddedOnly) {
  let addedLines = new Map()
  try {
    addedLines = getAddedLines(rootDir, isStagedOnly ? ['--cached'] : [addedBaseRef || 'HEAD'])
  } catch {
    // Outside a git repository nothing is added, so no advisory finding is kept.
  }
  for (const name of Object.keys(advisory)) {
    advisory[name] = advisory[name].filter((item) => isOnAddedLine(rootDir, item, addedLines))
  }
}

if (isPhraseDiffMode) {
  const addedLines = getAddedLines(rootDir, changedSinceBase ? [changedSinceBase] : ['--cached'])
  narrativePhrases = narrativePhrases.filter((item) => isOnAddedLine(rootDir, item, addedLines))
}

const { stats } = ctx
const advisoryTotal = Object.values(advisory).reduce((sum, items) => sum + items.length, 0)
const totalIssues =
  (isStrictMode ? advisoryTotal : 0) +
  narrativePhrases.length +
  findings.thirdPersonFunctions.length +
  findings.bareStateFunctions.length +
  findings.functionNames.length +
  findings.narrativeTestTitles.length +
  findings.anglishComments.length +
  findings.narrativeTestAssertions.length +
  findings.anthropomorphicAsync.length +
  findings.uiWords.length +
  findings.proseDocs.length +
  findings.uiStrings.length

const fileCounts = {}
const countedGroups = {
  ...findings,
  narrativePhrases,
  ...(isStrictMode ? advisory : {}),
}
for (const cat of Object.keys(countedGroups)) {
  for (const item of countedGroups[cat]) {
    fileCounts[item.file] = (fileCounts[item.file] || 0) + 1
  }
}
const sortedFiles = Object.entries(fileCounts).sort((a, b) => b[1] - a[1])

const thirdPersonBreakdown = {}
for (const item of findings.thirdPersonFunctions) {
  thirdPersonBreakdown[item.func] = (thirdPersonBreakdown[item.func] || 0) + 1
}
const sortedThirdPerson = Object.entries(thirdPersonBreakdown).sort((a, b) => b[1] - a[1])

// Report Display
console.log('\n======================================================================')
console.log('       NUMEN DEEP SLOP & NARRATIVE ARCHITECTURAL AUDIT REPORT')
console.log('======================================================================')
console.log(`Target path : ${rootDir}`)
console.log(
  `Scope       : ${filterLang === 'all' ? 'Full-stack (TS/Vue + Go)' : filterLang.toUpperCase()}`,
)
if (isStagedOnly) console.log(`Mode        : Staged files only`)
if (changedSinceBase)
  console.log(
    `Mode        : Files changed since ${changedSinceRef} (${changedSinceBase.slice(0, 12)})`,
  )
if (filterCategory) console.log(`Category    : ${filterCategory}`)
if (filterWord) console.log(`Filter word : ${filterWord}`)
console.log('----------------------------------------------------------------------')
console.log(
  `5. 3rd-person singular functions (carries, reads, names)  : ${findings.thirdPersonFunctions.length}`,
)
console.log(
  `6. Verb and bare participle function names (getActive)  : ${findings.bareStateFunctions.length}`,
)
console.log(
  `6b. Function names without a verb or predicate (Name, Opened), type names of a gerund or participle (Listing)  : ${findings.functionNames.length}`,
)
console.log(
  `7. Narrative test titles (storytelling in tests)          : ${findings.narrativeTestTitles.length}`,
)
console.log(
  `8. Anglish comments (hands back, comes to, stands on)     : ${findings.anglishComments.length}`,
)
console.log(
  `11. Narrative test assertions (stands at, told to)        : ${findings.narrativeTestAssertions.length}`,
)
console.log(
  `13. Anthropomorphic async primitives (wake, nap)          : ${findings.anthropomorphicAsync.length}`,
)
console.log(
  `21. Narrative UI copy in words files (that…, so…, That…)  : ${findings.uiWords.length}`,
)
console.log(
  `22. Narrative prose in Markdown (wear, hands over, speaks...)  : ${findings.proseDocs.length}`,
)
console.log(
  `23. Narrative prose in strings and manifests a person reads : ${findings.uiStrings.length}`,
)
console.log(
  `24. Narrative phrases (lets go, is told)                    : ${narrativePhrases.length}`,
)
for (const rule of PHRASE_RULES) {
  const count = narrativePhrases.filter((item) => item.word === rule.name).length
  if (count > 0) console.log(`      ${rule.name.padEnd(16)}: ${count}`)
}
console.log('----------------------------------------------------------------------')
console.log(
  `ADVISORY PROSE RULES${isStrictMode ? ' (counted, --strict)' : ' (not counted; use --strict)'}`,
)
for (const [name, items] of Object.entries(advisory)) {
  console.log(`  ${name.padEnd(16)}: ${items.length}`)
}
console.log('----------------------------------------------------------------------')
console.log(`FRONTEND VIOLATIONS (TypeScript / Vue)                    : ${stats.frontendTotal}`)
console.log(`BACKEND VIOLATIONS (Go)                                   : ${stats.backendTotal}`)
console.log(`TOTAL DETECTED ISSUES                                     : ${totalIssues}`)
console.log(
  `OFFENDING FILES COUNT                                     : ${sortedFiles.length} (out of ${ctx.totalScannedFiles} total scanned files)`,
)
console.log('======================================================================\n')

if (sortedThirdPerson.length > 0) {
  console.log('Top 3rd-Person Singular Functions (Rule 2 AGENTS.md):')
  for (const [func, count] of sortedThirdPerson.slice(0, 10)) {
    console.log(`  - ${func.padEnd(16)}: ${count}`)
  }
  console.log('')
}

if (!isSummaryOnly && sortedFiles.length > 0) {
  console.log('Worst Offending Files (Frontend & Backend):')
  for (const [file, count] of sortedFiles.slice(0, 20)) {
    console.log(`  ${count.toString().padStart(4)} : ${file}`)
  }
  console.log('')
}

if (isJsonOutput) {
  const targetJson = jsonOutPath || path.join(rootDir, 'narrative-report.json')
  const dir = path.dirname(targetJson)
  if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true })
  fs.writeFileSync(
    targetJson,
    JSON.stringify(
      {
        scannedAt: new Date().toISOString(),
        rootDir,
        filterLang,
        frontendTotal: stats.frontendTotal,
        backendTotal: stats.backendTotal,
        totalIssues,
        findings,
        narrativePhrases,
        advisory,
      },
      null,
      2,
    ),
    'utf8',
  )
  console.log(`📄 Full detailed report saved to: ${targetJson}\n`)
}

if (isCheckMode && totalIssues > 0) {
  console.log('Findings:')
  for (const [category, items] of Object.entries(countedGroups)) {
    for (const item of items) {
      const label = item.word || item.title || item.kind || ''
      console.log(
        `  ${item.file}:${item.line} [${category}${label ? `: ${label}` : ''}] ${item.text}`,
      )
    }
  }
  console.log('')
  process.exit(1)
}

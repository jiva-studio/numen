import fs from 'node:fs'
import path from 'node:path'
import { readEnglishTexts, translateDocument } from '../../../shared/manifestTexts.mjs'
import { applyAutoFixes } from './autofix.mjs'
import {
  findFunctionNames,
  findPossibleFunctionNames,
  findTypeNames,
  getNameFault,
  getTypeNameFault,
  isGoAccessor,
} from './function-names.mjs'
import { getContractMemberLines, isFunctionMember } from './resolved-types.mjs'
import {
  ADVISORY_COMMENT_RULES,
  EXTENSIONS,
  MANIFEST_TEXT_KEYS,
  MAX_GO_TEST_NAME_LENGTH,
  MAX_TS_TEST_TITLE_LENGTH,
  NARRATIVE_GO_TEST_WORDS,
  RE_ANY_STRING,
  RE_ERROR_STRING,
  RE_FUNC_NAP,
  RE_GO_SUBTEST,
  RE_GO_TEST_ASSERTION_NARRATIVE,
  RE_GO_TEST_FUNC,
  RE_GO_TEST_MESSAGE,
  RE_GO_THIRD_PERSON_FUNC,
  RE_PROMISE_WAKE,
  RE_TS_TEST_TITLE,
  RE_TS_THIRD_PERSON_FUNC,
  RE_UI_STRING,
  RE_WORDS_FILE,
  findDeclaredFunctionName,
  findDocProseRule,
  findPhraseRule,
  findProseRule,
  findUiWordsRule,
  getGoTestWords,
  isStateName,
} from './rules.mjs'

/** Returns the part of a line before its first `//`. */
function removeLineComment(line) {
  const start = line.indexOf('//')
  return start === -1 ? line : line.slice(0, start)
}

/** Checks the English strings a person reads in one manifest.json: titles, descriptions, details and labels. */
function scanManifest(filePath, content, relPath, ctx) {
  if (!ctx.shouldCheckCategory('ui-strings')) return
  let manifest
  try {
    manifest = translateDocument(JSON.parse(content), readEnglishTexts(path.dirname(filePath)))
  } catch {
    return
  }
  const visit = (node, key) => {
    if (typeof node === 'string') {
      if (!MANIFEST_TEXT_KEYS.has(key)) return
      const rule = findProseRule(node)
      if (rule) {
        ctx.findings.uiStrings.push({
          file: relPath,
          line: 1,
          lang: 'json',
          word: rule.name,
          text: `${key}: ${node.slice(0, 120)}`,
        })
        ctx.stats.frontendTotal++
      }
    } else if (Array.isArray(node)) {
      for (const item of node) visit(item, key)
    } else if (node && typeof node === 'object') {
      for (const [name, value] of Object.entries(node)) visit(value, name)
    }
  }
  visit(manifest, '')
}

export function scanFile(filePath, ctx) {
  const {
    rootDir,
    filterLang,
    filterWord,
    isFixMode,
    findings,
    advisory,
    narrativePhrases,
    nameState,
    stats,
    shouldCheckCategory,
  } = ctx
  const relBase =
    fs.existsSync(rootDir) && fs.statSync(rootDir).isFile() ? path.dirname(rootDir) : rootDir
  const relPath = path.relative(relBase, filePath) || path.basename(filePath)
  const ext = path.extname(filePath)
  const baseNameOfFile = path.basename(filePath)
  const isManifest = baseNameOfFile === 'manifest.json'
  if (!EXTENSIONS.has(ext) && !isManifest) return

  const isGo = ext === '.go'
  const isTs = ext === '.ts' || ext === '.tsx' || ext === '.js' || ext === '.jsx' || ext === '.vue'
  const isCode = isGo || isTs
  if (filterLang === 'ts' && isGo) return
  if (filterLang === 'go' && !isGo) return
  ctx.totalScannedFiles++

  const baseName = path.basename(filePath)
  if (
    path.resolve(filePath) === path.join(import.meta.dirname, 'check.mjs') ||
    path.resolve(filePath) === path.join(import.meta.dirname, 'check.test.mjs')
  )
    return
  if (baseName.endsWith('_pb.ts') || baseName.endsWith('_pb.js') || baseName.endsWith('.pb.go'))
    return
  nameState.inInterface = false
  nameState.inTypeBlock = false
  let content
  try {
    content = fs.readFileSync(filePath, 'utf8')
  } catch {
    return
  }

  const contractLines =
    isTs && /\bimplements\b/.test(content) ? getContractMemberLines(filePath) : new Set()
  if (isManifest) {
    scanManifest(filePath, content, relPath, ctx)
    return
  }

  if (isFixMode) {
    const modified = applyAutoFixes(content)
    if (modified !== content) {
      fs.writeFileSync(filePath, modified, 'utf8')
      content = modified
    }
  }

  const lines = content.split('\n')
  const isDoc = ext === '.md' || ext === '.mdx'
  const isTestFile = /(?:_test\.go|\.test\.[mc]?[jt]sx?|\.stories\.[jt]s)$/.test(baseName)
  let isInFence = false
  const isStorybook = relPath.split(path.sep).includes('.storybook')
  // Test fixtures are named for what they build, and words files for the message they hold.
  const isNameExempt =
    isTestFile || /\.spec\.[mc]?[jt]sx?$/.test(baseName) || RE_WORDS_FILE.test(baseName)

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const lineNum = i + 1
    const trimmed = line.trim()
    const isCommentLine =
      trimmed.startsWith('//') ||
      trimmed.startsWith('/*') ||
      trimmed.startsWith('*') ||
      (!isDoc && trimmed.startsWith('<!--'))

    // 6b. Function names that do not start with a verb or a predicate
    if (isCode && !isNameExempt && !isCommentLine && shouldCheckCategory('function-names')) {
      const lineWithoutStrings = line
        .replace(/"(?:[^"\\]|\\.)*"/g, '""')
        .replace(/`[^`]*`/g, '``')
        .replace(/'(?:[^'\\]|\\.)*'/g, "''")
      const possible = new Set(findPossibleFunctionNames(lineWithoutStrings, isGo))
      const declaredNames = contractLines.has(lineNum)
        ? []
        : findFunctionNames(lineWithoutStrings, isGo, nameState)
      for (const funcName of [...declaredNames, ...possible]) {
        const fault = getNameFault(funcName, isGo)
        if (
          !fault ||
          (possible.has(funcName) && fault === 'bare-noun') ||
          (filterWord && filterWord !== funcName)
        )
          continue
        if (
          possible.has(funcName) &&
          /^\s+(?:readonly\s+)?[a-z][A-Za-z0-9_$]*\??\s*:\s*[A-Z]/.test(lineWithoutStrings) &&
          !isFunctionMember(filePath, funcName, lineNum)
        )
          continue
        const item = {
          file: relPath,
          line: lineNum,
          lang: isGo ? 'go' : 'ts',
          func: funcName,
          word: fault,
          text: trimmed,
        }
        findings.functionNames.push(item)
        if (isGo) stats.backendTotal++
        else stats.frontendTotal++
      }
      for (const typeName of isGo ? findTypeNames(lineWithoutStrings, nameState) : []) {
        const fault = getTypeNameFault(typeName)
        if (!fault || (filterWord && filterWord !== typeName)) continue
        const item = {
          file: relPath,
          line: lineNum,
          lang: 'go',
          func: typeName,
          word: fault,
          text: trimmed,
        }
        findings.functionNames.push(item)
        stats.backendTotal++
      }
    }

    if (isStorybook) continue

    // 23. Plain prose: Markdown documents, comments, the strings a person reads, and test messages
    if (isDoc) {
      if (/^\s*(?:```|~~~)/.test(line)) isInFence = !isInFence
      else if (!isInFence && shouldCheckCategory('prose')) {
        const rule = findDocProseRule(line)
        if (rule) {
          findings.proseDocs.push({
            file: relPath,
            line: lineNum,
            lang: 'doc',
            word: rule.name,
            text: trimmed.slice(0, 140),
          })
          stats.frontendTotal++
        }
      }
    } else {
      if (isCommentLine && shouldCheckCategory('comments')) {
        const rule = findProseRule(line)
        if (rule) {
          findings.anglishComments.push({
            file: relPath,
            line: lineNum,
            lang: isGo ? 'go' : 'ts',
            word: rule.name,
            text: trimmed.slice(0, 140),
          })
          if (isGo) stats.backendTotal++
          else stats.frontendTotal++
        }
      } else if (isCode && !isCommentLine && shouldCheckCategory('ui-strings')) {
        const isGoTestMessage = isGo && isTestFile && RE_GO_TEST_MESSAGE.test(line)
        if (!isTestFile || isGoTestMessage) {
          for (const m of line.matchAll(RE_ANY_STRING)) {
            const rule = findProseRule(m[1] ?? m[2] ?? m[3] ?? '')
            if (!rule) continue
            findings.uiStrings.push({
              file: relPath,
              line: lineNum,
              lang: isGo ? 'go' : 'ts',
              word: rule.name,
              text: trimmed.slice(0, 140),
            })
            if (isGo) stats.backendTotal++
            else stats.frontendTotal++
            break
          }
        }
      }
      const testTitle = isTestFile && !isGo ? RE_TS_TEST_TITLE.exec(line)?.[1] : null
      const titleRule = testTitle ? findProseRule(testTitle) : null
      if (titleRule && shouldCheckCategory('tests')) {
        findings.narrativeTestTitles.push({
          file: relPath,
          line: lineNum,
          lang: 'ts',
          title: testTitle,
          text: trimmed,
        })
        stats.frontendTotal++
      }
    }

    // 24. Narrative phrases in test titles, Go test names, t.Run names and comments
    if (!isDoc && shouldCheckCategory('phrases')) {
      let phraseText = null
      if (isCommentLine) phraseText = trimmed
      else if (isGo && isTestFile) {
        const goName = RE_GO_TEST_FUNC.exec(line)?.[1]
        phraseText = goName ? getGoTestWords(goName) : (RE_GO_SUBTEST.exec(line)?.[1] ?? null)
      } else if (isTs && (isTestFile || /\.spec\.[mc]?[jt]sx?$/.test(baseName))) {
        phraseText = RE_TS_TEST_TITLE.exec(line)?.[1] ?? null
      }
      const rule = phraseText ? findPhraseRule(phraseText) : null
      if (rule) {
        narrativePhrases.push({
          file: relPath,
          line: lineNum,
          lang: isGo ? 'go' : 'ts',
          word: rule.name,
          text: `${trimmed.slice(0, 140)} -> Write a subject, a standard verb and concrete nouns, e.g. ${rule.use}`,
        })
      }
    }

    const lineWithoutStrings = line
      .replace(/"(?:[^"\\]|\\.)*"/g, '""')
      .replace(/`[^`]*`/g, '``')
      .replace(/'(?:[^'\\]|\\.)*'/g, "''")

    // 5. Third-person singular function names
    if (isCode && !isCommentLine && shouldCheckCategory('third-person')) {
      const m = isGo ? RE_GO_THIRD_PERSON_FUNC.exec(line) : RE_TS_THIRD_PERSON_FUNC.exec(line)
      if (m && !(isGo && isGoAccessor(line))) {
        const funcName = m[1]
        if (!filterWord || filterWord === funcName) {
          findings.thirdPersonFunctions.push({
            file: relPath,
            line: lineNum,
            lang: isGo ? 'go' : 'ts',
            func: funcName,
            text: trimmed,
          })
          if (isGo) stats.backendTotal++
          else stats.frontendTotal++
        }
      }
    }

    // 6. Function names of a verb and one bare participle or adjective
    if ((isCode || ext === '.mjs') && !isCommentLine && shouldCheckCategory('bare-state-name')) {
      const funcName = findDeclaredFunctionName(lineWithoutStrings, isGo)
      if (funcName && isStateName(funcName) && (!filterWord || filterWord === funcName)) {
        findings.bareStateFunctions.push({
          file: relPath,
          line: lineNum,
          lang: isGo ? 'go' : 'ts',
          func: funcName,
          text: trimmed,
        })
        if (isGo) stats.backendTotal++
        else stats.frontendTotal++
      }
    }

    // 7. Narrative test titles
    if (isCode && shouldCheckCategory('tests')) {
      if (isGo) {
        const testMatch = RE_GO_TEST_FUNC.exec(line)
        if (testMatch) {
          const funcName = testMatch[1]
          const matchedWord = NARRATIVE_GO_TEST_WORDS.find((w) => funcName.includes(w))
          if (matchedWord && (!filterWord || filterWord === matchedWord.toLowerCase())) {
            findings.narrativeTestTitles.push({
              file: relPath,
              line: lineNum,
              lang: 'go',
              title: funcName,
              text: trimmed,
            })
            stats.backendTotal++
          }
        }
      } else {
        const testMatch = RE_TS_TEST_TITLE.exec(line)
        if (testMatch) {
          const title = (testMatch[1] || '').trim()
          const isNarrativeTitle = /\b(said|asked|beside|stands|tells|comes|hands|held)\b/i.test(
            title,
          )
          if (isNarrativeTitle && (!filterWord || title.toLowerCase().includes(filterWord))) {
            findings.narrativeTestTitles.push({
              file: relPath,
              line: lineNum,
              lang: 'ts',
              title,
              text: trimmed,
            })
            stats.frontendTotal++
          }
        }
      }
    }

    // 11. Narrative assertions in tests
    if (isCode && shouldCheckCategory('test-assertions')) {
      if (isGo) {
        const m = RE_GO_TEST_ASSERTION_NARRATIVE.exec(line)
        if (m) {
          findings.narrativeTestAssertions.push({
            file: relPath,
            line: lineNum,
            lang: 'go',
            text: trimmed,
          })
          stats.backendTotal++
        }
      }
    }

    // 13. Anthropomorphic async primitives
    if (isCode && shouldCheckCategory('async')) {
      if (RE_PROMISE_WAKE.test(line) || RE_FUNC_NAP.test(line)) {
        findings.anthropomorphicAsync.push({
          file: relPath,
          line: lineNum,
          lang: isGo ? 'go' : 'ts',
          text: trimmed,
        })
        if (isGo) stats.backendTotal++
        else stats.frontendTotal++
      }
    }

    // 21. UI copy in words files
    if (
      isTs &&
      !isCommentLine &&
      shouldCheckCategory('ui-words') &&
      RE_WORDS_FILE.test(baseName) &&
      !baseName.includes('.test.')
    ) {
      const code = removeLineComment(line)
      if (!/(?:^\s*import\b)|(?:\bfrom\s+['"])/.test(code)) {
        for (const m of code.matchAll(RE_UI_STRING)) {
          const text = m[1] ?? m[2] ?? m[3] ?? ''
          const rule = findUiWordsRule(text)
          if (rule) {
            findings.uiWords.push({
              file: relPath,
              line: lineNum,
              lang: 'ts',
              word: rule.name,
              text: text.trim(),
            })
            stats.frontendTotal++
          }
        }
      }
    }

    // 22. Advisory prose rules
    if (isCode && isCommentLine && shouldCheckCategory('advisory')) {
      for (const rule of ADVISORY_COMMENT_RULES) {
        const m = rule.re.exec(line)
        if (m) {
          advisory[rule.name].push({
            file: relPath,
            line: lineNum,
            lang: isGo ? 'go' : 'ts',
            word: m[0].toLowerCase(),
            text: trimmed.slice(0, 140),
          })
        }
      }
    }

    if (isCode && !isCommentLine && shouldCheckCategory('advisory')) {
      const errText = RE_ERROR_STRING.exec(line)?.[1]
      if (errText) {
        const hit = [ADVISORY_COMMENT_RULES[1], ADVISORY_COMMENT_RULES[2]]
          .map((r) => r.re.exec(errText))
          .find(Boolean)
        if (hit)
          advisory['error-prose'].push({
            file: relPath,
            line: lineNum,
            lang: isGo ? 'go' : 'ts',
            word: hit[0].toLowerCase(),
            text: trimmed.slice(0, 140),
          })
      }
    }
    if (isCode && shouldCheckCategory('advisory')) {
      const goName = isGo ? RE_GO_TEST_FUNC.exec(line)?.[1] : null
      const tsTitle = !isGo ? RE_TS_TEST_TITLE.exec(line)?.[1] : null
      if (goName && goName.length > MAX_GO_TEST_NAME_LENGTH) {
        advisory['long-test-name'].push({
          file: relPath,
          line: lineNum,
          lang: 'go',
          word: goName,
          text: trimmed,
        })
      } else if (tsTitle && tsTitle.length > MAX_TS_TEST_TITLE_LENGTH) {
        advisory['long-test-name'].push({
          file: relPath,
          line: lineNum,
          lang: 'ts',
          word: tsTitle.slice(0, 60),
          text: trimmed,
        })
      }
    }
  }
}

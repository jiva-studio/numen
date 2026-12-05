import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { parse as parseVue } from '@vue/compiler-sfc'
import ts from 'typescript'
import { REPO_ROOT, failOnFindings, listShippedFiles, requireMatches } from '../../../lib/graph.mjs'

/** The host: the code every window and every plugin loads. Copies between plugins are allowed and out of scope. */
const HOST_SCOPE = [
  'apps/desktop',
  'libs/ui',
  'libs/plugin/loader',
  'libs/plugin/manager',
  'libs/core/client',
]
const SOURCE = /\.(ts|vue)$/
const MIN_BYTES = 300

const isSourceToCompare = (file) => SOURCE.test(file) && !file.endsWith('.d.ts')

/** The tokens of a TypeScript source, comments and layout left out. */
function readTokens(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  const tokens = []
  const visit = (node) => {
    if (node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode) return
    const children = node.getChildren(source)
    if (children.length === 0) tokens.push(`${node.kind}:${node.getText(source)}`)
    else children.forEach(visit)
  }
  visit(source)
  return tokens
}

/** What a file says: the tokens of its script, and the template and the styles of a component as written. */
function readContent(file, text) {
  if (!file.endsWith('.vue')) return readTokens(file, text)
  const { descriptor } = parseVue(text, { filename: file })
  const blocks = [descriptor.script, descriptor.scriptSetup, descriptor.template, ...descriptor.styles]
  return blocks.filter(Boolean).flatMap((block) => [
    block.type,
    ...(block.type === 'script' ? readTokens(`${file}.ts`, block.content) : [block.content.trim()]),
  ])
}

/**
 * The files of a host that say the same, each with the file it repeats. A file under 300 bytes is a
 * declaration, not a copy.
 *
 * @param {Array<{ file: string, text: string }>} files
 */
export function findIdenticalFiles(files) {
  const byContent = new Map()
  for (const { file, text } of files) {
    if (!isSourceToCompare(file) || Buffer.byteLength(text) <= MIN_BYTES) continue
    const hash = createHash('sha256').update(JSON.stringify(readContent(file, text))).digest('hex')
    byContent.set(hash, [...(byContent.get(hash) ?? []), file])
  }
  const findings = []
  for (const group of byContent.values()) {
    for (const file of group.slice(1)) {
      findings.push({ file, line: 1, symbol: `says the same as ${group[0]}` })
    }
  }
  return { findings, read: files.length }
}

export function verifyNoIdenticalFiles() {
  const files = listShippedFiles(HOST_SCOPE).map((file) => ({
    file,
    text: fs.readFileSync(path.join(REPO_ROOT, file), 'utf8'),
  }))
  const found = findIdenticalFiles(files)
  requireMatches('Source files of the host', found.read)
  failOnFindings('Two files of the host say the same: the code belongs in one library', found.findings)
}

export const DUPLICATE_FILES_VERIFIERS = [
  {
    id: 'no-identical-files-in-the-host',
    scope: 'apps',
    module: 'duplication',
    name: 'No Two Source Files of the Host Say the Same',
    run: verifyNoIdenticalFiles,
  },
]

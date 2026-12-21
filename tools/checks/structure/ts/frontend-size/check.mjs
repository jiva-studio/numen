import { parse as parseVue } from '@vue/compiler-sfc'
import fs from 'node:fs'
import path from 'node:path'
import postcss from 'postcss'
import ts from 'typescript'
import { REPO_ROOT, failOnFindings, listShippedFiles, requireMatches } from '../../../lib/graph.mjs'
import { getFrontendRoots } from '../frontend-layout/check.mjs'

/**
 * The lines of code one slice may hold, and the props one component may take. A slice is the frontend's package:
 * one concern behind one `index.ts`, so it takes the limit of a Go package (`go/source-size`, 3000 lines of code).
 * A component with more props than twelve renders several things a caller sets apart, and is cut into components
 * that each take their part.
 */
export const MAX_SLICE_LINES = 3000
export const MAX_COMPONENT_PROPS = 12

const SEGMENTS = ['lib', 'api', 'model', 'ui']
const SUPPORT = ['testing', 'fixtures', 'testdata']
const SLICED_LAYERS = ['entities', 'features', 'pages', 'screens']

const isSourceFile = (file) => /\.(ts|vue)$/.test(file) && !/\.d\.ts$/.test(file)

/** The flat root a file belongs to, or undefined. */
function getFlatRoot(file) {
  return /^(plugins\/[^/.][^/]*\/frontend)\//.exec(file)?.[1] ?? getFrontendRoots().flat.map((one) => one.root).find((root) => file.startsWith(`${root}/`))
}

/** The slice a file belongs to, as the folder of the slice, or undefined for a file outside any slice. */
export function getSlice(file, slicedFlatRoots = new Set()) {
  for (const { root } of getFrontendRoots().layered) {
    if (!file.startsWith(`${root}/`)) continue
    const [layer, slice, ...rest] = file.slice(root.length + 1).split('/')
    if (SLICED_LAYERS.includes(layer) && rest.length > 0 && !SUPPORT.includes(slice)) return `${root}/${layer}/${slice}`
    return undefined
  }
  const flat = getFlatRoot(file)
  if (!flat) return undefined
  const [slice, ...rest] = file.slice(flat.length + 1).split('/')
  if (rest.length === 0 || SUPPORT.includes(slice)) return undefined
  if (SEGMENTS.includes(slice)) return slicedFlatRoots.has(flat) ? undefined : flat
  return `${flat}/${slice}`
}

/** The lines of a script that hold a token; a token over several lines counts each of them. */
function countScriptLines(text) {
  const source = ts.createSourceFile('script.ts', text, ts.ScriptTarget.Latest, true)
  const lines = new Set()
  const visit = (node) => {
    if (node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode) return
    const children = node.getChildren(source)
    if (children.length === 0 && node.kind !== ts.SyntaxKind.EndOfFileToken) {
      const first = source.getLineAndCharacterOfPosition(node.getStart(source)).line
      const last = source.getLineAndCharacterOfPosition(Math.max(node.getStart(source), node.getEnd() - 1)).line
      for (let line = first; line <= last; line++) lines.add(line)
    }
    for (const child of children) visit(child)
  }
  visit(source)
  return lines.size
}

/** The lines of `text` that hold more than whitespace once the given ranges are blanked. */
function countLinesOutside(text, ranges) {
  let bare = text
  for (const [start, end] of ranges) bare = bare.slice(0, start) + bare.slice(start, end).split('').map((one) => (one === '\n' ? one : ' ')).join('') + bare.slice(end)
  return bare.split('\n').filter((line) => line.trim() !== '').length
}

const NODE_COMMENT = 3

function listTemplateComments(node, base, ranges = []) {
  for (const child of node.children ?? []) {
    if (child.type === NODE_COMMENT) ranges.push([child.loc.start.offset - base, child.loc.end.offset - base])
    else listTemplateComments(child, base, ranges)
  }
  return ranges
}

function countTemplateLines(block) {
  return countLinesOutside(block.content, listTemplateComments(block.ast, block.loc.start.offset))
}

function countStyleLines(block) {
  const ranges = []
  postcss.parse(block.content).walkComments((comment) => {
    const start = comment.source.start.offset
    ranges.push([start, start + comment.toString().length])
  })
  return countLinesOutside(block.content, ranges)
}

/** The lines of code of a `.ts` or `.vue` file: its blank and comment lines are not counted. */
export function countCodeLines(file, text) {
  if (!file.endsWith('.vue')) return countScriptLines(text)
  const { descriptor } = parseVue(text, { filename: file, templateParseOptions: { comments: true } })
  const scripts = [descriptor.script, descriptor.scriptSetup].filter(Boolean)
  const template = descriptor.template ? countTemplateLines(descriptor.template) : 0
  return scripts.reduce((sum, block) => sum + countScriptLines(block.content), 0) + template + descriptor.styles.reduce((sum, block) => sum + countStyleLines(block), 0)
}

/**
 * The slices with more lines of code than the limit.
 *
 * @param {Array<{ file: string, text: string }>} files The shipped source files
 * @param {number} limit The most lines of code of one slice
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findLargeSlices(files, limit = MAX_SLICE_LINES) {
  const slicedFlatRoots = new Set()
  for (const { file } of files) {
    const flat = getFlatRoot(file)
    if (!flat) continue
    const [slice, ...rest] = file.slice(flat.length + 1).split('/')
    if (rest.length > 0 && !SEGMENTS.includes(slice) && !SUPPORT.includes(slice)) slicedFlatRoots.add(flat)
  }
  const bySlice = new Map()
  for (const { file, text } of files) {
    const slice = getSlice(file, slicedFlatRoots)
    if (slice) bySlice.set(slice, (bySlice.get(slice) ?? 0) + countCodeLines(file, text))
  }
  const findings = [...bySlice]
    .filter(([, lines]) => lines > limit)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([slice, lines]) => ({ file: slice, line: 1, symbol: `the slice has ${lines} lines of code, more than ${limit}` }))
  return { findings, read: bySlice.size }
}

/** Reads the declarations of a module once, by file. */
class TypeIndex {
  constructor(readFile) {
    this.readFile = readFile
    this.sources = new Map()
  }

  getSource(file) {
    if (!this.sources.has(file)) {
      const text = this.readFile(file)
      this.sources.set(file, text === null ? null : ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true))
    }
    return this.sources.get(file)
  }

  /** The file a relative or `@/` module specifier of `from` names, or null. */
  resolveModule(from, specifier) {
    let base
    if (specifier.startsWith('.')) base = path.posix.join(path.posix.dirname(from), specifier)
    else if (specifier.startsWith('@/')) {
      const root = getFrontendRoots().layered.find((one) => from.startsWith(`${one.root}/`))
      if (!root) return null
      base = path.posix.join(root.root, specifier.slice(2))
    } else return null
    for (const candidate of [base, `${base}.ts`, `${base}/index.ts`]) {
      if (candidate.endsWith('.ts') && this.getSource(candidate)) return candidate
    }
    return null
  }

  /** The declaration of the type `name` in `file`, followed through imports and re-exports, or null. */
  findType(file, name, seen = new Set()) {
    const key = `${file}#${name}`
    if (seen.has(key)) return null
    seen.add(key)
    const source = this.getSource(file)
    if (!source) return null
    for (const statement of source.statements) {
      if ((ts.isInterfaceDeclaration(statement) || ts.isTypeAliasDeclaration(statement)) && statement.name.text === name) return { file, node: statement }
    }
    for (const statement of source.statements) {
      if (ts.isImportDeclaration(statement) && statement.importClause?.namedBindings && ts.isNamedImports(statement.importClause.namedBindings)) {
        const binding = statement.importClause.namedBindings.elements.find((one) => one.name.text === name)
        if (binding && isPackageSpecifier(statement.moduleSpecifier.text)) return { file, node: null }
        const target = binding && this.resolveModule(file, statement.moduleSpecifier.text)
        if (target) return this.findType(target, (binding.propertyName ?? binding.name).text, seen)
      }
      if (ts.isExportDeclaration(statement) && statement.moduleSpecifier) {
        const target = this.resolveModule(file, statement.moduleSpecifier.text)
        if (!target) continue
        if (!statement.exportClause) {
          const found = this.findType(target, name, seen)
          if (found) return found
        } else if (ts.isNamedExports(statement.exportClause)) {
          const binding = statement.exportClause.elements.find((one) => one.name.text === name)
          if (binding) return this.findType(target, (binding.propertyName ?? binding.name).text, seen)
        }
      }
    }
    return null
  }

  /** The names of the members of a type node, or null when the type cannot be read from the source. */
  listMembers(file, node) {
    if (ts.isTypeLiteralNode(node)) return node.members.map((one) => one.name?.getText() ?? '')
    if (ts.isParenthesizedTypeNode(node)) return this.listMembers(file, node.type)
    if (ts.isIntersectionTypeNode(node)) {
      const parts = node.types.map((one) => this.listMembers(file, one))
      return parts.some((one) => one === null) ? null : [...new Set(parts.flat())]
    }
    if (ts.isTypeReferenceNode(node)) {
      const name = node.typeName.getText()
      const args = node.typeArguments ?? []
      if (['Readonly', 'Partial', 'Required'].includes(name) && args.length === 1) return this.listMembers(file, args[0])
      if ((name === 'Omit' || name === 'Pick') && args.length === 2) {
        const keys = listLiteralKeys(args[1])
        if (keys === null) return null
        if (name === 'Pick') return keys
        const members = this.listMembers(file, args[0])
        return members === null ? null : members.filter((one) => !keys.includes(one))
      }
      const found = this.findType(file, name)
      if (!found) return null
      if (!found.node) return []
      return this.listDeclarationMembers(found.file, found.node)
    }
    return null
  }

  listDeclarationMembers(file, node) {
    if (ts.isTypeAliasDeclaration(node)) return this.listMembers(file, node.type)
    const own = node.members.map((one) => one.name?.getText() ?? '')
    const bases = (node.heritageClauses ?? []).flatMap((clause) => clause.types).map((one) => this.listHeritage(file, one))
    if (bases.some((one) => one === null)) return null
    return [...new Set([...own, ...bases.flat()])]
  }

  listHeritage(file, expression) {
    const found = this.findType(file, expression.expression.getText())
    if (!found) return null
    return found.node ? this.listDeclarationMembers(found.file, found.node) : []
  }
}

/**
 * Whether a module specifier names a package: its props are the props of a component of that package, which the
 * rule reads there, and the component that passes them on declares none of them.
 */
const isPackageSpecifier = (specifier) => !specifier.startsWith(".") && !specifier.startsWith("@/")

function listLiteralKeys(node) {
  const parts = ts.isUnionTypeNode(node) ? node.types : [node]
  const keys = parts.map((one) => (ts.isLiteralTypeNode(one) && ts.isStringLiteral(one.literal) ? one.literal.text : null))
  return keys.includes(null) ? null : keys
}

/** The `defineProps` and `defineModel` calls of a script. */
function findPropMacros(source) {
  let propsCall = null
  const modelCalls = []
  const visit = (node) => {
    if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
      if (node.expression.text === 'defineProps' && !propsCall) propsCall = node
      else if (node.expression.text === 'defineModel') modelCalls.push(node)
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return { propsCall, modelCalls }
}

function getModelPropName(call) {
  const first = call.arguments[0]
  return first && ts.isStringLiteral(first) ? first.text : 'modelValue'
}

/**
 * The components that take more props than the limit, and those whose props cannot be read from the source.
 *
 * @param {string[]} components The shipped `.vue` files
 * @param {(file: string) => string | null} readFile The text of a file of the repository, or null
 * @param {number} limit The most props of one component
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findWideComponents(components, readFile, limit = MAX_COMPONENT_PROPS) {
  const index = new TypeIndex(readFile)
  const findings = []
  let read = 0
  for (const file of components) {
    const { descriptor } = parseVue(readFile(file), { filename: file })
    const block = descriptor.scriptSetup
    if (!block) continue
    const scriptFile = file.replace(/\.vue$/, '.vue.ts')
    const source = ts.createSourceFile(scriptFile, block.content, ts.ScriptTarget.Latest, true)
    index.sources.set(scriptFile, source)
    const { propsCall, modelCalls } = findPropMacros(source)
    if (!propsCall && modelCalls.length === 0) continue
    read += 1
    const anchor = propsCall ?? modelCalls[0]
    const line = source.getLineAndCharacterOfPosition(anchor.getStart()).line + block.loc.start.line
    let members = []
    if (propsCall) {
      if (propsCall.typeArguments?.length === 1) members = index.listMembers(scriptFile, propsCall.typeArguments[0])
      else if (propsCall.arguments[0] && ts.isObjectLiteralExpression(propsCall.arguments[0])) members = propsCall.arguments[0].properties.map((one) => one.name?.getText() ?? '')
      else if (propsCall.arguments[0] && ts.isArrayLiteralExpression(propsCall.arguments[0])) members = propsCall.arguments[0].elements.map((one) => one.getText())
      else members = null
    }
    if (members === null) findings.push({ file, line, symbol: 'the props of the component cannot be read from its source' })
    else {
      const total = new Set([...members, ...modelCalls.map(getModelPropName)]).size
      if (total > limit) findings.push({ file, line, symbol: `the component takes ${total} props, more than ${limit}` })
    }
  }
  return { findings, read }
}

const readRepoFile = (file) => {
  const full = path.join(REPO_ROOT, file)
  return fs.existsSync(full) && fs.statSync(full).isFile() ? fs.readFileSync(full, 'utf8') : null
}

const FRONTEND_PATHS = ['apps', 'libs', 'plugins']

export function verifySliceSize() {
  const files = listShippedFiles(FRONTEND_PATHS).filter(isSourceFile).map((file) => ({ file, text: readRepoFile(file) }))
  const { findings, read } = findLargeSlices(files)
  requireMatches('Slices', read)
  failOnFindings('A slice holds more lines of code than one package may', findings)
}

export function verifyComponentProps() {
  const components = listShippedFiles(FRONTEND_PATHS).filter((file) => file.endsWith('.vue'))
  const { findings, read } = findWideComponents(components, readRepoFile)
  requireMatches('Components with props', read)
  failOnFindings('A component takes more props than one component may', findings)
}

export const FRONTEND_SIZE_VERIFIERS = [
  {
    id: 'slice-size',
    scope: 'libs',
    module: 'boundary',
    name: 'A Slice Holds at Most 3000 Lines of Code',
    run: verifySliceSize,
  },
  {
    id: 'component-props',
    scope: 'libs',
    module: 'boundary',
    name: 'A Component Takes at Most Twelve Props',
    run: verifyComponentProps,
  },
]

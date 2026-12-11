import path from 'node:path'
import { parse as parseVue } from '@vue/compiler-sfc'
import ts from 'typescript'
import { walkScripts } from './app-inputs.mjs'

const isFunctionLike = (node) =>
  ts.isFunctionDeclaration(node) ||
  ts.isFunctionExpression(node) ||
  ts.isArrowFunction(node) ||
  ts.isMethodDeclaration(node)

/** The DOM calls named `create...`, which are no factories of the window. */
const DOM_CREATORS = new Set([
  'createElement',
  'createElementNS',
  'createTextNode',
  'createComment',
  'createRange',
  'createDocumentFragment',
  'createEvent',
  'createNodeIterator',
  'createTreeWalker',
  'createObjectURL',
  'createImageBitmap',
])

const FACTORY_NAME = /^create[A-Z]/

const hasAsyncModifier = (node) =>
  ts.getModifiers?.(node)?.some((one) => one.kind === ts.SyntaxKind.AsyncKeyword) ?? false

/**
 * The calls of a `create*` function and the `async` functions in the `<script setup>` of components. A component
 * draws state that a `model` segment made; making a part and waiting on a promise belong there.
 *
 * @param {Array<{ file: string, text: string }>} files The files to read; only `.vue` files are examined
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findFactoriesInScriptSetup(files) {
  const findings = []
  const components = files.filter((one) => one.file.endsWith('.vue'))
  let read = 0
  for (const { file, text } of components) {
    const { descriptor } = parseVue(text, { filename: file })
    if (!descriptor.scriptSetup) continue
    read += 1
    walkScripts(
      file,
      text,
      (source, lineOf) => {
        const visit = (node) => {
          if (ts.isCallExpression(node)) {
            const callee = node.expression
            const name = ts.isIdentifier(callee)
              ? callee.text
              : ts.isPropertyAccessExpression(callee)
                ? callee.name.text
                : undefined
            if (name && FACTORY_NAME.test(name) && !DOM_CREATORS.has(name)) {
              findings.push({ file, line: lineOf(node), symbol: `<script setup> calls ${name}` })
            }
          }
          if (isFunctionLike(node) && hasAsyncModifier(node)) {
            findings.push({
              file,
              line: lineOf(node),
              symbol: '<script setup> holds an async function',
            })
          }
          ts.forEachChild(node, visit)
        }
        visit(source)
      },
      { setupOnly: true },
    )
  }
  return { findings, read }
}

/** The names a parameter list binds, from identifiers and destructuring patterns. */
function getBoundNames(params) {
  const names = new Set()
  const collect = (name) => {
    if (ts.isIdentifier(name)) names.add(name.text)
    else
      for (const element of name.elements) if (ts.isBindingElement(element)) collect(element.name)
  }
  for (const param of params) collect(param.name)
  return names
}

/** Whether an expression is a bound name or a member chain that starts at one. */
function isParameterField(expression, names) {
  let current = expression
  while (ts.isPropertyAccessExpression(current) || ts.isNonNullExpression(current))
    current = current.expression
  return ts.isIdentifier(current) && names.has(current.text)
}

/** The expression a function returns when that is all it does, or undefined. */
function getOnlyReturned(fn) {
  const body = fn.body
  if (!body) return undefined
  if (!ts.isBlock(body)) return body
  return body.statements.length === 1 && ts.isReturnStatement(body.statements[0])
    ? body.statements[0].expression
    : undefined
}

const unwrap = (node) =>
  node && ts.isParenthesizedExpression(node) ? unwrap(node.expression) : node

/** The `create*` functions of a source with the node that names each. */
function listFactories(source) {
  const found = []
  const visit = (node) => {
    if (ts.isFunctionDeclaration(node) && node.name && FACTORY_NAME.test(node.name.text))
      found.push({ name: node.name.text, fn: node, at: node.name })
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      FACTORY_NAME.test(node.name.text) &&
      node.initializer &&
      (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer))
    ) {
      found.push({ name: node.name.text, fn: node.initializer, at: node.name })
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

/**
 * The `create*` functions that only copy fields of their parameters into the object they return, one by one, and
 * do nothing else. Such a factory adds a name and a hop, and the caller could pass the parts itself.
 *
 * @param {Array<{ file: string, text: string }>} files The files to read
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findPassThroughFactories(files) {
  const findings = []
  let read = 0
  for (const { file, text } of files) {
    walkScripts(file, text, (source, lineOf) => {
      for (const { name, fn, at } of listFactories(source)) {
        read += 1
        const returned = unwrap(getOnlyReturned(fn))
        if (!returned || !ts.isObjectLiteralExpression(returned) || returned.properties.length < 2)
          continue
        const names = getBoundNames(fn.parameters)
        const copies = returned.properties.every((one) =>
          ts.isShorthandPropertyAssignment(one)
            ? names.has(one.name.text)
            : ts.isPropertyAssignment(one) && isParameterField(one.initializer, names),
        )
        if (copies)
          findings.push({
            file,
            line: lineOf(at),
            symbol: `${name} only copies fields of its parameter`,
          })
      }
    })
  }
  return { findings, read }
}

/** Whether a syntax tree declares a property signature named `title`. */
function declaresTitleProp(source) {
  let found = false
  const visit = (node) => {
    if (found) return
    if (
      ts.isPropertySignature(node) &&
      node.name &&
      ts.isIdentifier(node.name) &&
      node.name.text === 'title'
    ) {
      found = true
      return
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

/** Whether a template attribute node binds the `title` attribute: `title="..."`, `:title="..."` or `v-bind:title="..."`. */
const isTitleAttribute = (prop) =>
  (prop.type === 6 && prop.name === 'title') ||
  (prop.type === 7 && prop.name === 'bind' && prop.arg?.content === 'title')

/**
 * The native `title` attributes in `<template>` blocks: on any HTML element, and on any component in `files` whose
 * props declare no `title`. Every hint uses `Tooltip` from `@numen/ui`.
 *
 * @param {Array<{ file: string, text: string }>} files The files to read
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findNativeTitleAttributes(files) {
  const byPath = new Map(files.map((one) => [one.file, one.text]))
  const components = files.filter((one) => one.file.endsWith('.vue'))
  const withoutTitleProp = new Set()
  for (const { file, text } of components) {
    const typesText = byPath.get(file.replace(/\.vue$/, '.types.ts'))
    let hasTitle = false
    walkScripts(file, text, (source) => {
      if (declaresTitleProp(source)) hasTitle = true
    })
    if (typesText) {
      walkScripts(file.replace(/\.vue$/, '.types.ts'), typesText, (source) => {
        if (declaresTitleProp(source)) hasTitle = true
      })
    }
    if (!hasTitle) withoutTitleProp.add(path.basename(file, '.vue'))
  }
  const findings = []
  let read = 0
  for (const { file, text } of components) {
    const { descriptor } = parseVue(text, { filename: file })
    if (!descriptor.template?.ast) continue
    read += 1
    const visit = (node) => {
      if (!node) return
      if (node.type === 1 && (node.tagType === 0 || withoutTitleProp.has(node.tag))) {
        for (const prop of node.props ?? []) {
          if (isTitleAttribute(prop)) {
            findings.push({
              file,
              line: prop.loc.start.line,
              symbol: `<${node.tag}> carries a native title attribute`,
            })
          }
        }
      }
      for (const child of node.children ?? []) visit(child)
    }
    visit(descriptor.template.ast)
  }
  return { findings, read }
}

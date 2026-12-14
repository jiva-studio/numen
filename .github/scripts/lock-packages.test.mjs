// A job that installs packages with install-lock-packages has no node_modules beyond them: every
// package its node scripts import, and every dependency of those, has to be on its list.
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { builtinModules } from 'node:module'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { parse } from 'acorn'
import { simple } from 'acorn-walk'
import { load } from 'js-yaml'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const WORKFLOWS = join(ROOT, '.github/workflows')
const ACTION = './.github/actions/install-lock-packages'
const LOCK = JSON.parse(readFileSync(join(ROOT, 'package-lock.json'), 'utf8')).packages

/** The text a string literal or the leading text of a template literal holds, else undefined. */
function readStaticText(node) {
  if (node?.type === 'Literal' && typeof node.value === 'string') return node.value
  if (node?.type === 'TemplateLiteral') return node.quasis[0].value.cooked
  return undefined
}

function isRequire(callee) {
  if (callee.type === 'Identifier') return callee.name === 'require'
  return (
    callee.type === 'MemberExpression' &&
    callee.object.type === 'Identifier' &&
    callee.object.name === 'require' &&
    callee.property.type === 'Identifier' &&
    callee.property.name === 'resolve'
  )
}

/**
 * The modules a script imports, by specifier: its import and export declarations, its `import()`
 * calls and its `require` and `require.resolve` calls. A template specifier gives its leading text.
 */
function listSpecifiers(source) {
  const tree = parse(source, { ecmaVersion: 'latest', sourceType: 'module', allowHashBang: true })
  const specifiers = []
  const add = (node) => {
    const text = readStaticText(node)
    if (text) specifiers.push(text)
  }
  simple(tree, {
    ImportDeclaration: (node) => add(node.source),
    ExportNamedDeclaration: (node) => add(node.source),
    ExportAllDeclaration: (node) => add(node.source),
    ImportExpression: (node) => add(node.source),
    CallExpression: (node) => {
      if (isRequire(node.callee)) add(node.arguments[0])
    },
  })
  return specifiers
}

function readPackageName(specifier) {
  const parts = specifier.split('/')
  return specifier.startsWith('@') ? parts.slice(0, 2).join('/') : parts[0]
}

function isBuiltin(specifier) {
  return specifier.startsWith('node:') || builtinModules.includes(specifier.split('/')[0])
}

/** The files a path names, with a `*` in the file name matched against its folder. */
function expandPath(path) {
  if (!path.includes('*')) return [join(ROOT, path)]
  const folder = join(ROOT, dirname(path))
  const pattern = new RegExp('^' + basename(path).replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*') + '$')
  return readdirSync(folder)
    .filter((name) => pattern.test(name))
    .map((name) => join(folder, name))
}

/** The repository scripts the run steps of a job start with `node`. */
function listScripts(job) {
  return (job.steps ?? [])
    .filter((step) => step.run)
    .flatMap((step) => step.run.split('\n'))
    .flatMap((line) => {
      const match = line.match(/(?:^|[\s;&|(])node\s+(.*)$/)
      if (!match) return []
      return match[1]
        .split(/\s+/)
        .filter((token) => /^[\w.*/-]+\.m?js$/.test(token) && !token.startsWith('node_modules/'))
        .flatMap(expandPath)
    })
}

/** The packages a script and the repository files it imports load, by name, with the importer. */
function listImportedPackages(scripts) {
  const packages = new Map()
  const seen = new Set()
  const pending = [...scripts]
  while (pending.length > 0) {
    const file = pending.pop()
    if (seen.has(file)) continue
    seen.add(file)
    assert.ok(existsSync(file), 'a workflow runs ' + relative(ROOT, file) + ', which does not exist')
    for (const specifier of listSpecifiers(readFileSync(file, 'utf8'))) {
      if (specifier.startsWith('.')) {
        const target = resolve(dirname(file), specifier)
        if (/\.m?js$/.test(target) && existsSync(target)) pending.push(target)
      } else if (!isBuiltin(specifier)) {
        const name = readPackageName(specifier)
        if (!packages.has(name)) packages.set(name, relative(ROOT, file))
      }
    }
  }
  return packages
}

/** A package and the dependencies package-lock.json gives it, all the way down. */
function listWithDependencies(name) {
  const all = new Set()
  const pending = [name]
  while (pending.length > 0) {
    const next = pending.pop()
    if (all.has(next)) continue
    all.add(next)
    const entry = LOCK['node_modules/' + next]
    assert.ok(entry, next + ' is not in package-lock.json')
    pending.push(...Object.keys(entry.dependencies ?? {}))
  }
  return all
}

function listJobs() {
  return readdirSync(WORKFLOWS)
    .filter((file) => file.endsWith('.yml'))
    .flatMap((file) =>
      Object.entries(load(readFileSync(join(WORKFLOWS, file), 'utf8')).jobs ?? {}).map(([id, job]) => ({
        name: file + ' ' + id,
        job,
      })),
    )
    .map(({ name, job }) => ({
      name,
      job,
      installed: (job.steps ?? [])
        .filter((step) => step.uses === ACTION)
        .flatMap((step) => String(step.with?.packages ?? '').split(/\s+/))
        .filter(Boolean),
    }))
    .filter(({ installed }) => installed.length > 0)
}

describe('the packages a job installs from the lock file', () => {
  const jobs = listJobs()

  it('are named by at least one job', () => {
    assert.ok(jobs.length > 0, 'no workflow uses ' + ACTION)
  })

  for (const { name, job, installed } of jobs) {
    it('cover every package the scripts of ' + name + ' import', () => {
      const scripts = listScripts(job)
      for (const [imported, importer] of listImportedPackages(scripts)) {
        for (const needed of listWithDependencies(imported)) {
          assert.ok(
            installed.includes(needed),
            name + ' does not install ' + needed + (needed === imported ? '' : ' (of ' + imported + ')') + ', which ' + importer + ' needs',
          )
        }
      }
    })
  }
})

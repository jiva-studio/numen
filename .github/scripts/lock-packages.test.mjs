// A job that installs packages with install-lock-packages has no node_modules beyond them: every
// package its node scripts import, and every dependency of those, has to be on its list.
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { builtinModules } from 'node:module'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const WORKFLOWS = join(ROOT, '.github/workflows')
const ACTION = './.github/actions/install-lock-packages'
const LOCK = JSON.parse(readFileSync(join(ROOT, 'package-lock.json'), 'utf8')).packages

// Dependencies a script never loads: js-yaml reads argparse in its command line alone.
const UNLOADED = { 'js-yaml': ['argparse'] }

// Static imports are read from the head of a module alone, where they stand, so that the source
// of a test fixture in a string is not taken for one.
const HEAD_IMPORT = /^\s*(?:import|export)\s+(?:[^'"`;]*?\s+from\s+)?['"]([^'"]+)['"];?/
const CALL = /\b(?:import|require|require\.resolve)\(\s*['"`]([^'"`$]+)/g

/** The modules a script imports, by specifier. */
function listSpecifiers(source) {
  const specifiers = []
  let rest = stripComments(source).replace(/^#!.*\n/, '')
  for (let match = rest.match(HEAD_IMPORT); match; match = rest.match(HEAD_IMPORT)) {
    specifiers.push(match[1])
    rest = rest.slice(match[0].length)
  }
  for (const [, specifier] of rest.matchAll(CALL)) specifiers.push(specifier)
  return specifiers
}

function stripComments(source) {
  return source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '')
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
    const unloaded = UNLOADED[next] ?? []
    pending.push(...Object.keys(entry.dependencies ?? {}).filter((one) => !unloaded.includes(one)))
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

import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { findIdenticalFiles } from './check.mjs'

const CHECKS_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')
const BODY = `export const openLink = (href: string): string => {\n  const here = new URL(href)\n  return here.protocol + here.host + '${'x'.repeat(300)}'\n}\n`

const found = (files) => findIdenticalFiles(files).findings.map((one) => `${one.file} ${one.symbol}`)

describe('two files that say the same', () => {
  it('fails the second, with the first it repeats', () => {
    assert.deepEqual(
      found([
        { file: 'apps/desktop/a/src/link.ts', text: BODY },
        { file: 'apps/desktop/b/src/link.ts', text: BODY },
      ]),
      ['apps/desktop/b/src/link.ts says the same as apps/desktop/a/src/link.ts'],
    )
  })

  it('fails a copy whose comments and layout differ', () => {
    const copy = `/** A note. */\n${BODY.replace(/\n {2}/g, '\n\n      ')}// end\n`
    assert.equal(found([
      { file: 'libs/ui/a.ts', text: BODY },
      { file: 'libs/ui/b.ts', text: copy },
    ]).length, 1)
  })

  it('fails a copy of a component', () => {
    const component = `<script setup lang="ts">\nconst label = '${'x'.repeat(300)}'\n</script>\n<template><p>{{ label }}</p></template>\n`
    assert.equal(found([
      { file: 'libs/ui/a.vue', text: component },
      { file: 'apps/desktop/x/b.vue', text: component },
    ]).length, 1)
  })

  it('passes files that differ in one token', () => {
    assert.deepEqual(found([
      { file: 'libs/ui/a.ts', text: BODY },
      { file: 'libs/ui/b.ts', text: BODY.replace('protocol', 'hostname') },
    ]), [])
  })

  it('passes a file of 300 bytes or less', () => {
    const small = 'export const a = 1\n'
    assert.deepEqual(found([
      { file: 'libs/ui/a.ts', text: small },
      { file: 'libs/ui/b.ts', text: small },
    ]), [])
  })
})

describe('the check on a tree', () => {
  const plant = (files) => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'duplicate-files-'))
    for (const [file, text] of Object.entries(files)) {
      fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true })
      fs.writeFileSync(path.join(root, file), text)
    }
    for (const args of [['init', '-q'], ['add', '-A'], ['-c', 'user.name=checks', '-c', 'user.email=checks@invalid', 'commit', '-q', '-m', 'tree']]) execFileSync('git', args, { cwd: root })
    return spawnSync('node', [path.join(CHECKS_DIR, 'run.mjs'), '--only', 'ts/duplicate-files'], { env: { ...process.env, NUMEN_CHECKS_ROOT: root }, encoding: 'utf8' })
  }

  it('rejects a file copied into two windows', () => {
    const run = plant({
      'apps/desktop/notes/ui/src/link.ts': BODY,
      'apps/desktop/cards/ui/src/link.ts': BODY,
    })
    assert.notEqual(run.status, 0)
    assert.match(run.stdout + run.stderr, /apps\/desktop\/flashcards\/src\/link\.ts:1/)
  })

  it('passes the same file in two plugins and in two tests', () => {
    const run = plant({
      'apps/desktop/notes/ui/src/link.ts': BODY,
      'plugins/a/frontend/link.ts': BODY,
      'plugins/b/frontend/link.ts': BODY,
      'apps/desktop/notes/ui/src/link.test.ts': BODY,
      'apps/desktop/cards/ui/src/link.test.ts': BODY,
    })
    assert.equal(run.status, 0, run.stdout + run.stderr)
  })
})

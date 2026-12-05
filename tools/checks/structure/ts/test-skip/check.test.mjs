import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, it } from 'node:test'
import { findBareSkips } from './check.mjs'

const CHECKS_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')

const lines = (text, file = 'a.test.ts') => findBareSkips(file, text).map((one) => `${one.line} ${one.symbol}`)

describe('a skip with no condition in a TypeScript test', () => {
  it('rejects xit, xtest and xdescribe', () => {
    assert.deepEqual(lines("xit('a', () => {})\nxtest('b', () => {})\nxdescribe('c', () => {})"), [
      '1 xit skips a test with no condition',
      '2 xtest skips a test with no condition',
      '3 xdescribe skips a test with no condition',
    ])
  })

  it('rejects a skip that names a test, takes a function, takes true or takes nothing', () => {
    assert.deepEqual(lines("it.skip('a', () => {})\ntest.skip(`b`, () => {})\ndescribe.skip('c', () => {})\ntest.describe.skip('d', () => {})\ntest.skip(true, 'x')\ntest.skip()"), [
      '1 it.skip skips a test with no condition',
      '2 test.skip skips a test with no condition',
      '3 describe.skip skips a test with no condition',
      '4 describe.skip skips a test with no condition',
      '5 test.skip skips a test with no condition',
      '6 test.skip skips a test with no condition',
    ])
  })

  it('accepts a skip that takes a condition and a skip under an if, a switch or a conditional expression', () => {
    assert.deepEqual(
      lines("test.skip(!isInstallable(), 'no installer')\ntest.skip(process.platform === 'win32', 'x')\nif (a) test.skip(true, 'x')\nswitch (a) { case 1: test.skip(true, 'x') }\nconst b = a ? it.skip('x', () => {}) : 1"),
      [],
    )
  })

  it('rejects a skip whose message names an issue, under a condition too', () => {
    assert.deepEqual(lines("if (a) test.skip(true, 'waits for #123')\ntest.skip(isWindows, 'see #9')"), [
      '1 test.skip names an issue',
      '2 test.skip names an issue',
    ])
  })

  it('rejects a parameterized skip', () => {
    assert.deepEqual(lines("it.skip.each([1, 2])('case', () => {})\nif (a) it.skip.each([1])('case', () => {})"), ['1 it.skip.each skips a test with no condition'])
  })

  it('rejects a parameterized skip whose title names an issue', () => {
    assert.deepEqual(lines("if (a) it.skip.each([1])('waits for #7', () => {})"), ['1 it.skip.each names an issue'])
  })

  it('rejects a skip whose title is no literal, and a title with an issue in a template', () => {
    assert.deepEqual(lines("const title = 'x'\nit.skip(title, () => {})\nif (a) it.skip(`waits #5 \${a}`, () => {})"), [
      '2 it.skip skips a test with no condition',
      '3 it.skip names an issue',
    ])
  })

  it('reads a call, not the text of a string, a comment or another method', () => {
    assert.deepEqual(lines("const text = \"test.skip('waits', () => {})\"\n// it.skip('is disabled', () => {})\nobject.skip('x')\nskip('x')"), [])
  })

  it('reads a component file', () => {
    assert.deepEqual(lines("it.skip('a', () => <div />)", 'a.test.tsx'), ['1 it.skip skips a test with no condition'])
  })
})

describe('the check on a tree', () => {
  it('rejects a skip planted in a tracked test file through the registry', () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'test-skip-'))
    fs.mkdirSync(path.join(root, 'libs/core/src'), { recursive: true })
    fs.writeFileSync(path.join(root, 'libs/core/src/planted.test.ts'), "it.skip('later', () => {})\n")
    for (const args of [['init', '-q'], ['add', '-A'], ['-c', 'user.name=checks', '-c', 'user.email=checks@invalid', 'commit', '-q', '-m', 'tree']]) execFileSync('git', args, { cwd: root })
    const run = spawnSync('node', [path.join(CHECKS_DIR, 'run.mjs'), '--only', 'ts/test-skip'], { env: { ...process.env, NUMEN_CHECKS_ROOT: root }, encoding: 'utf8' })

    assert.notEqual(run.status, 0)
    assert.match(run.stdout + run.stderr, /libs\/core\/src\/planted\.test\.ts:1/)
  })
})

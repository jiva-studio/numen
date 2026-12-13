import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findScriptSleeps } from './check.mjs'

describe('timed waits in a script test', () => {
  it('flags a promise that a timer settles after a delay', () => {
    assert.deepEqual(findScriptSleeps("it('pays', async () => {\n  await new Promise((resolve) => setTimeout(resolve, 400))\n})\n"), [2])
    assert.deepEqual(findScriptSleeps('const pause = (ms: number) =>\n  new Promise<void>((done) => window.setTimeout(() => done(), ms))\n'), [2])
    assert.deepEqual(findScriptSleeps('await page.evaluate((ms) => new Promise((resolve) => setTimeout(resolve, ms)), 3_000)\n'), [1])
  })

  it('flags a timer the file holds under another name', () => {
    assert.deepEqual(findScriptSleeps('const turn = globalThis.setTimeout\nawait new Promise((resolve) => turn(resolve, 20))\n'), [2])
  })

  it('flags waitForTimeout with a delay', () => {
    assert.deepEqual(findScriptSleeps('await page.waitForTimeout(500)\nawait page.waitForTimeout(0)\n'), [1])
  })

  it('leaves a flush with no delay or a delay of 0 alone', () => {
    assert.deepEqual(findScriptSleeps('await new Promise((resolve) => setTimeout(resolve, 0))\nawait new Promise((resolve) => setTimeout(resolve))\n'), [])
  })

  it('leaves a timer that settles no promise alone', () => {
    assert.deepEqual(findScriptSleeps('setup() {\n  setTimeout(() => (groups.value = [NAMES]), 700)\n}\n'), [])
    assert.deepEqual(findScriptSleeps('await new Promise((resolve) => {\n  setTimeout(() => (shown.value = true), 700)\n  resolve(undefined)\n})\n'), [])
  })

  it('leaves a timer alone where fake timers are on', () => {
    const hook = "beforeEach(() => {\n  vi.useFakeTimers()\n})\nconst answer = () => new Promise((resolve) => setTimeout(resolve, 40))\n"
    assert.deepEqual(findScriptSleeps(hook), [])
    const inTest = "it('pays', async () => {\n  vi.useFakeTimers()\n  await new Promise((resolve) => setTimeout(resolve, 40))\n})\n"
    assert.deepEqual(findScriptSleeps(inTest), [])
    const inDescribe = "describe('basket', () => {\n  beforeAll(() => {\n    vi.useFakeTimers()\n  })\n  it('pays', async () => {\n    await new Promise((resolve) => setTimeout(resolve, 40))\n  })\n})\n"
    assert.deepEqual(findScriptSleeps(inDescribe), [])
    const hookAfter = "const answer = () => new Promise((resolve) => setTimeout(resolve, 40))\nbeforeEach(() => {\n  vi.useFakeTimers()\n})\n"
    assert.deepEqual(findScriptSleeps(hookAfter), [])
  })

  it('flags a timer where fake timers are off', () => {
    const otherTest = "it('pays', () => {\n  vi.useFakeTimers()\n})\nconst answer = () => new Promise((resolve) => setTimeout(resolve, 40))\n"
    assert.deepEqual(findScriptSleeps(otherTest), [4])
    const before = "it('pays', async () => {\n  await new Promise((resolve) => setTimeout(resolve, 40))\n  vi.useFakeTimers()\n})\n"
    assert.deepEqual(findScriptSleeps(before), [2])
    const restored = "it('pays', async () => {\n  vi.useFakeTimers()\n  vi.useRealTimers()\n  await new Promise((resolve) => setTimeout(resolve, 40))\n})\n"
    assert.deepEqual(findScriptSleeps(restored), [4])
  })

  it('reads code, not comments and strings', () => {
    assert.deepEqual(findScriptSleeps("// await new Promise((resolve) => setTimeout(resolve, 400))\nconst text = 'page.waitForTimeout(500)'\n"), [])
  })
})

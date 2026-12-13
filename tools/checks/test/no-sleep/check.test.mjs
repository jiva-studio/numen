import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findGoSleeps, findScriptSleeps } from './check.mjs'

const goTest = (imports, body) => `package shop_test\n\nimport (\n${imports}\n)\n\nfunc TestBasket(t *testing.T) {\n${body}\n}\n`

describe('timed waits in a Go test', () => {
  it('flags time.Sleep, under any name of the package', () => {
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"', '\ttime.Sleep(50 * time.Millisecond)')), [9])
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\tclock "time"', '\tclock.Sleep(clock.Second)')), [9])
    assert.deepEqual(findGoSleeps('package shop\n\nimport "time"\n\nfunc wait() { time.Sleep(time.Second) }\n'), [5])
  })

  it('flags a bare receive from time.After and leaves the failure timeout of a select alone', () => {
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"', '\t<-time.After(time.Second)\n\tif true { <-time.After(time.Second) }')), [9, 10])
    const select = '\tselect {\n\tcase <-done:\n\tcase <-time.After(5 * time.Second):\n\t\tt.Fatal("the basket was never paid")\n\t}'
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"', select)), [])
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"', '\tfired := <-time.After(time.Second)\n\t_ = fired')), [])
  })

  it('leaves a sleep inside a bubble of testing/synctest alone, and flags one after it', () => {
    const body = '\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n\t\tsynctest.Wait()\n\t})\n\ttime.Sleep(time.Second)'
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"testing/synctest"\n\t"time"', body)), [14])
    const named = '\tbubble.Run(func() { time.Sleep(time.Hour) })'
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\tbubble "testing/synctest"\n\t"time"', named)), [])
  })

  it('flags a sleep inside synctest.Test of a package that is not testing/synctest', () => {
    const body = '\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n\t})'
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"\n\t"example.com/shop/testsupport/synctest"', body)), [11])
  })

  it('reads code, not comments and strings', () => {
    const body = '\t// time.Sleep(time.Second) waits too long\n\tsource := `time.Sleep(time.Second)`\n\tnote := "time.Sleep(1)"\n\t_, _ = source, note'
    assert.deepEqual(findGoSleeps(goTest('\t"testing"\n\t"time"', body)), [])
  })

  it('leaves a file that does not import time alone', () => {
    assert.deepEqual(findGoSleeps(goTest('\t"testing"', '\tclock.Sleep(1)')), [])
  })
})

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

  it('leaves the timers of a file on fake timers alone', () => {
    const fake = "beforeEach(() => {\n  vi.useFakeTimers()\n})\nconst answer = () => new Promise((resolve) => setTimeout(resolve, 40))\n"
    assert.deepEqual(findScriptSleeps(fake), [])
    const oneTest = "it('pays', () => {\n  vi.useFakeTimers()\n})\nconst answer = () => new Promise((resolve) => setTimeout(resolve, 40))\n"
    assert.deepEqual(findScriptSleeps(oneTest), [])
    const real = "it('pays', () => {\n  vi.useRealTimers()\n})\nconst answer = () => new Promise((resolve) => setTimeout(resolve, 40))\n"
    assert.deepEqual(findScriptSleeps(real), [4])
  })

  it('reads code, not comments and strings', () => {
    assert.deepEqual(findScriptSleeps("// await new Promise((resolve) => setTimeout(resolve, 400))\nconst text = 'page.waitForTimeout(500)'\n"), [])
  })
})

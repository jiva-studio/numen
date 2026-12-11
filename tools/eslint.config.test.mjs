import assert from 'node:assert/strict'
import path from 'node:path'
import { describe, it } from 'node:test'
import { ESLint } from 'eslint'

const TOOLS_DIR = import.meta.dirname

async function lintText(code, relativePath) {
  const eslint = new ESLint({ cwd: TOOLS_DIR })
  const [result] = await eslint.lintText(code, { filePath: path.join(TOOLS_DIR, relativePath) })
  return result.messages
}

describe('tools/eslint.config.mjs max-lines', () => {
  it('fails a non-test script over 500 lines', async () => {
    const code =
      Array.from({ length: 501 }, (_, i) => `export const v${i} = ${i}`).join('\n') + '\n'
    const messages = await lintText(code, '.planted-over-limit.mjs')
    assert.ok(
      messages.some((one) => one.ruleId === 'max-lines'),
      'expected max-lines error on 501-line script',
    )
  })

  it('passes a non-test script of 500 lines', async () => {
    const code =
      Array.from({ length: 500 }, (_, i) => `export const v${i} = ${i}`).join('\n') + '\n'
    const messages = await lintText(code, '.planted-at-limit.mjs')
    assert.deepEqual(
      messages.filter((one) => one.ruleId === 'max-lines'),
      [],
    )
  })

  it('allows a test script over 500 lines', async () => {
    const code =
      Array.from({ length: 505 }, (_, i) => `export const v${i} = ${i}`).join('\n') + '\n'
    const messages = await lintText(code, '.planted-long.test.mjs')
    assert.deepEqual(
      messages.filter((one) => one.ruleId === 'max-lines'),
      [],
    )
  })
})

import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, it } from 'node:test'
import { renderPart, splitIntoParts } from './llm/parts.mjs'
import { PROMPT_VERSION, SUMMARY_PROMPT, SYSTEM_PROMPT } from './llm/prompt.mjs'
import { reviewRequests } from './review.mjs'

const MODEL = 'claude-sonnet-5-5'

const lines = (count, text) =>
  Array.from({ length: count }, (_, index) => `${text} ${index}`).join('\n')

describe('Audit of the code in parts', () => {
  let base
  beforeEach(() => {
    base = mkdtempSync(join(tmpdir(), 'plugin-audit-parts-'))
  })
  afterEach(() => {
    rmSync(base, { recursive: true, force: true })
  })

  it('keeps every line once, in path order, and splits a file longer than a part', () => {
    const files = [
      { path: 'src/b.ts', content: lines(30, 'const b =') },
      { path: 'src/a.ts', content: lines(10, 'const a =') },
      { path: 'src/huge.ts', content: lines(200, 'const h =') },
    ]
    const parts = splitIntoParts(files, 1000)
    const pieces = parts.flat()
    assert.deepEqual(
      [...new Set(pieces.map((piece) => piece.path))],
      ['src/a.ts', 'src/b.ts', 'src/huge.ts'],
    )
    for (const file of files) {
      const kept = pieces
        .filter((piece) => piece.path === file.path)
        .flatMap((piece) => piece.lines)
        .join('\n')
      assert.equal(kept, file.content, file.path)
    }
    assert.ok(pieces.filter((piece) => piece.path === 'src/huge.ts').length > 1)
    for (const part of parts) {
      const size = part.flatMap((piece) => piece.lines).reduce((n, line) => n + line.length + 1, 0)
      assert.ok(size <= 1000, `a part holds ${size} characters`)
    }
  })

  it('numbers the lines of a part as they are in the file', () => {
    const [part] = splitIntoParts([{ path: 'a.go', content: 'package a\n\nfunc A() {}' }])
    const text = renderPart(part, 1, 1)
    assert.match(text, /<file path="a.go" lines="1-3">/)
    assert.match(text, /\n {5}3\tfunc A\(\) \{\}\n<\/file>/)
  })

  it('gives the agent every line of the plugin and keeps the worst verdict of the parts', async () => {
    const requestsDir = join(base, 'requests')
    mkdirSync(requestsDir)
    const files = [
      { path: 'backend/a.go', content: lines(40, '// a') },
      { path: 'backend/b.go', content: lines(40, '// b') },
      { path: 'frontend/c.ts', content: lines(40, '// c') },
    ]
    writeFileSync(
      join(requestsDir, 'org.example.json'),
      JSON.stringify({
        pluginId: 'org.example',
        mode: 'full',
        promptVersion: PROMPT_VERSION,
        model: MODEL,
        changedFiles: [],
        user: 'Plugin: org.example@1.0.0',
        staticFindings: [
          {
            id: 'S1',
            severity: 'warning',
            layer: 'static',
            rule: 'go-exec',
            file: 'frontend/c.ts',
            line: 2,
            message: 'Runs a process.',
          },
        ],
        files,
      }),
    )
    const messages = []
    const provider = {
      model: MODEL,
      modelName: 'Claude Sonnet 5.5',
      reviewFiles: async ({ user }) => {
        messages.push(user)
        const isSummary = user.includes(SUMMARY_PROMPT)
        const isBad = user.includes('<file path="backend/b.go"')
        const reply = isSummary
          ? { status: 'warn', summary: 'One part sends data out.', findings: [] }
          : isBad
            ? {
                status: 'warn',
                summary: 'Sends data.',
                findings: [
                  {
                    severity: 'warning',
                    rule: 'exfiltration',
                    file: 'backend/b.go',
                    line: 3,
                    message: 'Sends notes out.',
                  },
                ],
              }
            : { status: 'pass', summary: 'Fine.', findings: [] }
        return { result: JSON.stringify(reply), maxTurns: 40 }
      },
    }
    const outDir = join(base, 'out')
    const { reviewedPlugins } = await reviewRequests({
      requestsDir,
      outDir,
      provider,
      promptConfig: { systemPrompt: SYSTEM_PROMPT, promptVersion: PROMPT_VERSION },
      budget: 400,
    })
    assert.deepEqual(reviewedPlugins, ['org.example'])

    const partMessages = messages.filter((user) => !user.includes(SUMMARY_PROMPT))
    assert.ok(partMessages.length > 1)
    for (const file of files) {
      for (const line of file.content.split('\n')) {
        assert.ok(
          partMessages.some((user) => user.includes(`\t${line}\n`)),
          `${file.path}: ${line} reached no agent`,
        )
      }
    }
    const result = JSON.parse(readFileSync(join(outDir, 'org.example.json'), 'utf8'))
    assert.equal(result.status, 'warn')
    assert.equal(result.summary, 'One part sends data out.')
    assert.deepEqual(
      result.findings.map((finding) => finding.file),
      ['backend/b.go'],
    )
    assert.equal(result.parts, partMessages.length)
    const judging = partMessages.filter((user) =>
      user.includes('S1 [warning] go-exec frontend/c.ts:2'),
    )
    assert.equal(judging.length, 1)
    assert.ok(judging[0].includes('<file path="frontend/c.ts"'))
    assert.equal(result.coverage.charsRead, result.coverage.charsTotal)
    assert.equal(result.coverage.filesRead, 3)
  })
})

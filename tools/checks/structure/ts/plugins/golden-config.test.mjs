import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { describe, it } from 'node:test'
import { ESLint } from 'eslint'
import { REPO_ROOT } from '../../../lib/graph.mjs'

/** The files a plugin copies from the golden template. */
const TEMPLATE = path.join(REPO_ROOT, 'plugins/.example')

/** The lines of the messages of `ruleId` in the result of `file`. */
function findLines(results, file, ruleId) {
  const result = results.find((one) => one.filePath.endsWith(file))
  return [...new Set(result.messages.filter((one) => one.ruleId === ruleId).map((one) => one.line))]
}

/**
 * Lints planted files in a copy of the golden template. The copy lies inside the repository, in a folder whose name
 * starts with a dot, so the configuration resolves its packages the way a plugin does and no check reads it as a plugin.
 */
async function lintPlanted(files, run = (eslint) => eslint.lintFiles(Object.keys(files))) {
  const dir = fs.mkdtempSync(path.join(REPO_ROOT, 'plugins', '.golden-self-test-'))
  try {
    for (const name of ['eslint.config.js', 'tsconfig.json']) {
      fs.copyFileSync(path.join(TEMPLATE, name), path.join(dir, name))
    }
    fs.cpSync(path.join(TEMPLATE, 'numen-rules'), path.join(dir, 'numen-rules'), {
      recursive: true,
    })
    for (const [name, text] of Object.entries(files)) {
      fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true })
      fs.writeFileSync(path.join(dir, name), text)
    }
    return await run(new ESLint({ cwd: dir }))
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
}

/** The size and complexity rules every source of a window or a library is held to. */
const SIZE_RULES = [
  'complexity',
  'max-lines',
  'max-lines-per-function',
  'max-statements',
  'max-depth',
  'max-params',
  'no-nested-ternary',
]

/** The rules of `file` in the package at `cwd`, as the package configuration resolves them. */
async function resolveRules(cwd, file) {
  const config = await new ESLint({ cwd: path.join(REPO_ROOT, cwd) }).calculateConfigForFile(file)
  return config.rules
}

describe('the golden plugin configuration', () => {
  it('fails a lib file that imports a ui, model or api segment at any depth, or a component', async () => {
    const results = await lintPlanted({
      'frontend/deck/lib/cards.ts': [
        "import { cardSize } from '../../ui/cards'",
        "import { kinds } from '../model/kinds'",
        "import type { Preset } from '../../api/types.js'",
        "import { Button } from '@numen/ui'",
        "import { order } from './order'",
        "import { day } from '../../lib/day'",
        "import type { Deck } from '../types'",
        "import Badge from './Badge.vue'",
        "import { stats } from './api/stats'",
        "import { deep } from '../../../deck/x/model/deep'",
        "import { tab } from '../../../../ui/tab'",
        "import { kind } from '../../../lib/kind'",
        'export const all = [cardSize, kinds, Button, order, day, Badge, stats, deep, tab, kind]',
        'export type Both = Preset | Deck',
        '',
      ].join('\n'),
    })
    assert.deepEqual(
      findLines(results, 'frontend/deck/lib/cards.ts', 'no-restricted-imports'),
      [1, 2, 3, 8, 9, 10, 11],
    )
  })

  it('fails a lib file that reaches the browser, a timer, the clock, a DOM type or the DOM', async () => {
    const results = await lintPlanted({
      'frontend/deck/lib/browser.ts': [
        'export const agent = navigator.userAgent',
        'export const later = (run: () => void) => setTimeout(run, 1)',
        'export const stamp = () => Date.now()',
        'export const read = (element: HTMLElement) => element.id',
        'export const press = (event: KeyboardEvent) => event.key',
        "export const build = (host: { createElement: (tag: string) => object }) => host.createElement('div')",
        'export const ok = (press: { readonly key: string }) => press.key',
        '',
      ].join('\n'),
    })
    assert.deepEqual(
      findLines(results, 'frontend/deck/lib/browser.ts', 'numen/pure-segment'),
      [1, 2, 3, 4, 5, 6],
    )
  })

  it('applies the component rules of the base config to a plugin component', async () => {
    const props = Array.from({ length: 8 }, (_, i) => `  field${i}: string`).join('\n')
    const results = await lintPlanted({
      'frontend/ui/Wide.vue': `<script setup lang="ts">\ndefineProps<{\n${props}\n}>()\n</script>\n\n<template>\n  <div />\n</template>\n`,
      'frontend/ui/Small.vue': `<script setup lang="ts">\ndefineProps<{ title: string }>()\n</script>\n\n<template>\n  <div />\n</template>\n`,
    })
    assert.deepEqual(findLines(results, 'frontend/ui/Wide.vue', 'numen/max-inline-props'), [2])
    assert.deepEqual(findLines(results, 'frontend/ui/Small.vue', 'numen/max-inline-props'), [])
    const resolved = await new ESLint({
      cwd: path.join(REPO_ROOT, 'plugins/views-title-bar'),
    }).calculateConfigForFile('frontend/ui/TitleBar.vue')
    for (const rule of [
      'numen/max-inline-props',
      'numen/vue-script-sections',
      'numen/max-script-lines',
    ]) {
      assert.ok(resolved.rules[rule], `${rule} does not reach a plugin component`)
    }
  })

  it('sets every size and complexity rule that the base configuration sets for a source, to the same limit', async () => {
    const window = await resolveRules('apps/desktop/notes/ui', 'src/main.ts')
    const library = await resolveRules('libs/core/client', 'src/clients.ts')
    const golden = await lintPlanted(
      { 'frontend/lib/size.ts': 'export const size = 1\n' },
      (eslint) =>
        eslint.calculateConfigForFile('frontend/lib/size.ts').then((config) => config.rules),
    )
    for (const rule of SIZE_RULES) {
      const source = window[rule]?.[0] ? window[rule] : library[rule]
      assert.ok(source?.[0], `the base configuration does not set ${rule} for a source`)
      assert.deepEqual(
        golden[rule],
        source,
        `the golden configuration differs from the base configuration in ${rule}`,
      )
    }
  })

  it('fails a function of 81 lines', async () => {
    const body = Array.from({ length: 77 }, (_, i) => `  total += ${i}`).join('\n')
    const results = await lintPlanted({
      'frontend/deck/lib/long.ts': `export function sum() {\n  let total = 0\n${body}\n  return total\n}\n`,
    })
    assert.deepEqual(findLines(results, 'frontend/deck/lib/long.ts', 'max-lines-per-function'), [1])
  })

  it('fails a composable without Vue reactivity, an object-literal type assertion and a style declaration read in testing/', async () => {
    const results = await lintPlanted({
      'frontend/model/usePlain.ts': 'export function usePlain() {\n  return { value: 1 }\n}\n',
      'frontend/lib/cast.ts': 'interface Box { n: number }\nexport const box = { n: 1 } as Box\n',
      'frontend/testing/style.ts': 'export const read = (el: HTMLElement) => el.style.left\n',
    })
    assert.deepEqual(
      findLines(
        results,
        'frontend/model/usePlain.ts',
        'numen/enforce-vue-reactivity-in-composable',
      ),
      [1],
    )
    assert.deepEqual(
      findLines(results, 'frontend/lib/cast.ts', '@typescript-eslint/consistent-type-assertions'),
      [2],
    )
    assert.deepEqual(
      findLines(results, 'frontend/testing/style.ts', 'numen/no-style-declaration-read'),
      [1],
    )
  })
})

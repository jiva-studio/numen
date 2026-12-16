import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { countCodeLines, findLargeSlices, findWideComponents, getSlice } from './check.mjs'

const symbols = (found) => found.findings.map((one) => `${one.file}:${one.line} ${one.symbol}`)

describe('the slices', () => {
  it('finds the slice of a window, a UI library, a sliced plugin and a flat root, and none for shared, test support or a loose file', () => {
    assert.equal(getSlice('apps/desktop/notes/ui/src/pages/settings/ui/Page.vue'), 'apps/desktop/notes/ui/src/pages/settings')
    assert.equal(getSlice('libs/ui/workbench/src/features/palette/model/a.ts'), 'libs/ui/workbench/src/features/palette')
    assert.equal(getSlice('plugins/views-plex-graph/frontend/plex/ui/props.ts'), 'plugins/views-plex-graph/frontend/plex')
    assert.equal(getSlice('plugins/views-plex-graph/frontend/ui/Graph.vue', new Set(['plugins/views-plex-graph/frontend'])), undefined)
    assert.equal(getSlice('plugins/views-agent-chat/frontend/ui/Agent.vue'), 'plugins/views-agent-chat/frontend')
    assert.equal(getSlice('libs/core/client/src/lib/a.ts'), 'libs/core/client/src')
    assert.equal(getSlice('plugins/views-agent-chat/frontend/index.ts'), undefined)
    assert.equal(getSlice('plugins/views-agent-chat/frontend/testing/a.ts'), undefined)
    assert.equal(getSlice('apps/desktop/notes/ui/src/shared/lib/a.ts'), undefined)
    assert.equal(getSlice('apps/desktop/notes/ui/src/features/testing/a.ts'), undefined)
    assert.equal(getSlice('apps/desktop/notes/ui/src/features/a.ts'), undefined)
  })

  it('counts lines of code, not blank or comment lines, in a script and in each block of a component', () => {
    const script = ['/**', ' * A doc.', ' */', 'export const a = 1', '', '// note', 'export const b = `x', 'y`'].join('\n')
    assert.equal(countCodeLines('a.ts', script), 3)
    const component = ['<script setup lang="ts">', '// c', 'const a = 1', '</script>', '', '<template>', '  <!-- c -->', '  <div>', '  </div>', '</template>', '', '<style scoped>', '/* c */', '.a { color: red; }', '</style>'].join('\n')
    assert.equal(countCodeLines('A.vue', component), 4)
  })

  it('counts comment delimiters that are text of the template or a string of a style as code', () => {
    const component = ['<template>', '  <!--', '  c', '  -->', '  <p>', '    /* shown */', '  </p>', '</template>', '', '<style>', '.a::before {', '  content: "/*";', '}', '/* c */', '</style>'].join('\n')
    assert.equal(countCodeLines('A.vue', component), 6)
  })

  it('fails a slice over the limit and passes one at it, summed over its files', () => {
    const lines = (n) => Array.from({ length: n }, (_, i) => `export const a${i} = ${i}`).join('\n')
    const files = [
      { file: 'apps/desktop/notes/ui/src/pages/settings/model/a.ts', text: lines(3) },
      { file: 'apps/desktop/notes/ui/src/pages/settings/ui/b.ts', text: lines(2) },
      { file: 'apps/desktop/notes/ui/src/pages/vault/model/a.ts', text: lines(4) },
      { file: 'apps/desktop/notes/ui/src/shared/lib/a.ts', text: lines(9) },
    ]
    const found = findLargeSlices(files, 4)
    assert.deepEqual(symbols(found), ['apps/desktop/notes/ui/src/pages/settings:1 the slice has 5 lines of code, more than 4'])
    assert.equal(found.read, 2)
  })

  it('counts root segments of a flat frontend as one slice, failing over the 3000-line limit and passing under it', () => {
    const lines = (n) => Array.from({ length: n }, (_, i) => `export const a${i} = ${i}`).join('\n')
    const files = [
      { file: 'plugins/tools-sync/frontend/ui/View.ts', text: lines(1500) },
      { file: 'plugins/tools-sync/frontend/model/state.ts', text: lines(1000) },
      { file: 'plugins/tools-sync/frontend/api/rpc.ts', text: lines(500) },
      { file: 'plugins/tools-sync/frontend/lib/format.ts', text: lines(1) },
      { file: 'plugins/views-agent-chat/frontend/ui/Agent.ts', text: lines(1500) },
      { file: 'plugins/views-agent-chat/frontend/lib/format.ts', text: lines(1499) },
    ]
    const found = findLargeSlices(files)
    assert.deepEqual(symbols(found), ['plugins/tools-sync/frontend:1 the slice has 3001 lines of code, more than 3000'])
    assert.equal(found.read, 2)
  })

  it('excludes root segments of a sliced plugin from slice counting while counting its named slices', () => {
    const lines = (n) => Array.from({ length: n }, (_, i) => `export const a${i} = ${i}`).join('\n')
    const files = [
      { file: 'plugins/views-plex-graph/frontend/plex/ui/Graph.ts', text: lines(2) },
      { file: 'plugins/views-plex-graph/frontend/ui/Shell.ts', text: lines(4) },
      { file: 'plugins/views-plex-graph/frontend/lib/layout.ts', text: lines(4) },
    ]
    const found = findLargeSlices(files, 4)
    assert.deepEqual(symbols(found), [])
    assert.equal(found.read, 1)
  })
})

describe('the props of a component', () => {
  const tree = {
    'plugins/p/frontend/plex/ui/Wide.vue': '<script setup lang="ts">\nimport type { WideProps } from \'./props\'\nconst props = withDefaults(defineProps<WideProps>(), {})\n</script>\n',
    'plugins/p/frontend/plex/ui/props.ts': "import type { Base } from '../model'\nexport interface WideProps extends Base { c: number; d: number }\n",
    'plugins/p/frontend/plex/model/index.ts': "export * from './base'\n",
    'plugins/p/frontend/plex/model/base.ts': 'export interface Base { a: string; b: string }\n',
    'plugins/p/frontend/plex/ui/Narrow.vue': '<script setup lang="ts">\ndefineProps<Omit<{ a: 1; b: 2; c: 3 }, \'c\'> & { d: 4 }>()\n</script>\n',
    'plugins/p/frontend/plex/ui/Runtime.vue': '<script setup>\ndefineProps({ a: String, b: Number, c: Boolean, d: Array })\n</script>\n',
    'plugins/p/frontend/plex/ui/Foreign.vue': "<script setup lang=\"ts\">\nimport type { PrimitiveProps } from 'reka-ui'\nimport type { Missing } from './missing'\ndefineProps<PrimitiveProps & Missing>()\n</script>\n",
    'plugins/p/frontend/plex/ui/Passing.vue': "<script setup lang=\"ts\">\nimport type { PrimitiveProps } from 'reka-ui'\ndefineProps<PrimitiveProps & { a: 1; b: 2 }>()\n</script>\n",
    'plugins/p/frontend/plex/ui/WithModels.vue': "<script setup lang=\"ts\">\ndefineProps<{ a: 1; b: 2 }>()\nconst value = defineModel<string>()\nconst title = defineModel<string>('title')\n</script>\n",
    'plugins/p/frontend/plex/ui/ModelsOnly.vue': "<script setup lang=\"ts\">\nconst a = defineModel<string>()\nconst b = defineModel<string>('b')\nconst c = defineModel<string>('c')\nconst d = defineModel<string>('d')\n</script>\n",
    'plugins/p/frontend/plex/ui/Plain.vue': '<template><div /></template>\n',
  }
  const readFile = (file) => tree[file] ?? null

  it('counts the members of a type, followed through imports, re-exports, extends, Omit and intersections, runtime objects and defineModel calls; a type of a package adds none, and a local type it cannot find fails', () => {
    const found = findWideComponents(Object.keys(tree).filter((one) => one.endsWith('.vue')), readFile, 3)
    assert.deepEqual(symbols(found), [
      'plugins/p/frontend/plex/ui/Wide.vue:3 the component takes 4 props, more than 3',
      'plugins/p/frontend/plex/ui/Runtime.vue:2 the component takes 4 props, more than 3',
      'plugins/p/frontend/plex/ui/Foreign.vue:4 the props of the component cannot be read from its source',
      'plugins/p/frontend/plex/ui/WithModels.vue:2 the component takes 4 props, more than 3',
      'plugins/p/frontend/plex/ui/ModelsOnly.vue:2 the component takes 4 props, more than 3',
    ])
    assert.equal(found.read, 7)
  })
})

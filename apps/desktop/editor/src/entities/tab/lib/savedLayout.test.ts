import { expect, it } from 'vitest'
import { branch, createPane } from '@numen/workbench'
import { readSavedLayout } from './savedLayout'

const tabs = ['a', 'b']
const left = createPane('left', ['a'])
const right = createPane('right', ['b'])
const split = branch('root', [left, right], [0.4, 0.6])
const layout = { root: split, focus: 'left', axis: 'horizontal' }

it('reads a valid horizontal layout', () => {
  expect(readSavedLayout(JSON.stringify(layout), tabs)).toEqual({
    ok: true,
    value: layout,
  })
})

it('reads a valid vertical layout', () => {
  const vertical = { ...layout, axis: 'vertical' }
  expect(readSavedLayout(JSON.stringify(vertical), tabs)).toEqual({
    ok: true,
    value: vertical,
  })
})

it('reads an empty root pane with null active tab', () => {
  const empty = { root: createPane('only', []), focus: 'only', axis: 'horizontal' }
  expect(readSavedLayout(JSON.stringify(empty), [])).toEqual({
    ok: true,
    value: empty,
  })
})

it('accepts branch sizes within the floating-point epsilon boundary', () => {
  const third = createPane('third', ['c'])
  const threeWay = branch('root', [left, right, third], [0.5, 0.25, 0.25 + 3 * Number.EPSILON])
  const boundary = { root: threeWay, focus: 'left', axis: 'horizontal' }
  expect(readSavedLayout(JSON.stringify(boundary), ['a', 'b', 'c'])).toEqual({
    ok: true,
    value: boundary,
  })
})

it.each([
  ['invalid JSON', '{', tabs],
  ['null root JSON', 'null', tabs],
  ['primitive JSON', '"text"', tabs],
  ['array JSON', '[]', tabs],
  ['invalid root', '{}', tabs],
  ['null root node', JSON.stringify({ ...layout, root: null }), tabs],
  ['array root node', JSON.stringify({ ...layout, root: [] }), tabs],
  ['unknown axis', JSON.stringify({ ...layout, axis: 'left' }), tabs],
  ['empty axis', JSON.stringify({ ...layout, axis: '' }), tabs],
  ['non-string focus', JSON.stringify({ ...layout, focus: 123 }), tabs],
  ['unknown focused pane', JSON.stringify({ ...layout, focus: 'root' }), tabs],
  [
    'empty node id',
    JSON.stringify({ root: createPane('', []), focus: '', axis: 'horizontal' }),
    [],
  ],
  ['non-string node id', JSON.stringify({ ...layout, root: { ...left, id: 42 } }), ['a']],
  ['duplicate node id', JSON.stringify({ ...layout, root: { ...split, id: left.id } }), tabs],
  [
    'non-array pane tabs',
    JSON.stringify({ ...layout, root: { kind: 'pane', id: 'left', tabs: 'a', active: 'a' } }),
    ['a'],
  ],
  [
    'empty root pane with non-null active',
    JSON.stringify({ root: createPane('only', [], 'a'), focus: 'only', axis: 'horizontal' }),
    [],
  ],
  [
    'empty non-root pane',
    JSON.stringify({
      root: branch('root', [createPane('left', ['a', 'b']), createPane('right', [])], [0.5, 0.5]),
      focus: 'left',
      axis: 'horizontal',
    }),
    tabs,
  ],
  ['duplicate tab', JSON.stringify({ ...layout, root: createPane('left', ['a', 'b', 'a']) }), tabs],
  ['absent tab', JSON.stringify({ ...layout, root: left }), tabs],
  [
    'unknown active tab',
    JSON.stringify({ ...layout, root: createPane('left', tabs, 'gone') }),
    tabs,
  ],
  ['invalid pane size', JSON.stringify({ ...layout, root: { ...split, sizes: [-1, 2] } }), tabs],
  ['zero pane size', JSON.stringify({ ...layout, root: { ...split, sizes: [0, 1] } }), tabs],
  [
    'non-number pane size',
    JSON.stringify({ ...layout, root: { ...split, sizes: ['0.4', 0.6] } }),
    tabs,
  ],
  ['missing pane size', JSON.stringify({ ...layout, root: { ...split, sizes: [1] } }), tabs],
  ['invalid total size', JSON.stringify({ ...layout, root: { ...split, sizes: [1, 1] } }), tabs],
  [
    'unknown node kind with valid branch fields',
    JSON.stringify({ ...layout, root: { ...split, kind: 'split' } }),
    tabs,
  ],
  [
    'branch with single child',
    JSON.stringify({
      root: branch('root', [createPane('left', tabs)], [1]),
      focus: 'left',
      axis: 'horizontal',
    }),
    tabs,
  ],
  [
    'branch with non-array children',
    JSON.stringify({ ...layout, root: { kind: 'branch', id: 'root', children: null, sizes: [] } }),
    tabs,
  ],
])('rejects a saved workspace with %s', (_reason, json, expectedTabs) => {
  expect(readSavedLayout(json, expectedTabs)).toEqual({ ok: false, error: 'invalid-layout' })
})

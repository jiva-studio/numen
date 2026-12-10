/**
 * How SVG references in a blog article survive the sanitizer that prefixes their ids.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import rehypeSanitize, { defaultSchema } from 'rehype-sanitize'
import { rehypeSvgRefs } from '../src/plugins/rehype-svg-refs.mjs'

const schema = {
  ...defaultSchema,
  tagNames: [...defaultSchema.tagNames, 'svg', 'defs', 'marker', 'pattern', 'line', 'rect'],
  attributes: {
    ...defaultSchema.attributes,
    marker: ['id'],
    pattern: ['id'],
    line: ['markerEnd'],
    rect: ['fill'],
  },
}

const el = (tagName, properties, children = []) => ({ type: 'element', tagName, properties, children })

function render(children) {
  const tree = { type: 'root', children: [el('svg', {}, children)] }
  const clean = rehypeSanitize(schema)(tree)
  rehypeSvgRefs()(clean)
  return clean.children[0].children
}

test('an arrow keeps its marker after the marker id is prefixed', () => {
  const [defs, line] = render([
    el('defs', {}, [el('marker', { id: 'sync-arrow' })]),
    el('line', { markerEnd: 'url(#sync-arrow)' }),
  ])
  assert.equal(defs.children[0].properties.id, 'user-content-sync-arrow')
  assert.equal(line.properties.markerEnd, 'url(#user-content-sync-arrow)')
})

test('a hatched rectangle keeps its pattern after the pattern id is prefixed', () => {
  const [, rect] = render([
    el('defs', {}, [el('pattern', { id: 'vad-pad-hatch' })]),
    el('rect', { fill: 'url(#vad-pad-hatch)' }),
  ])
  assert.equal(rect.properties.fill, 'url(#user-content-vad-pad-hatch)')
})

test('a reference to an id the page does not have is left as written', () => {
  const [rect] = render([el('rect', { fill: 'url(#elsewhere)' })])
  assert.equal(rect.properties.fill, 'url(#elsewhere)')
})

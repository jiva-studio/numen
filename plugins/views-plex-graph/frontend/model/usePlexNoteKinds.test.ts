/**
 * What the tab knows of a note once the core has reported it: its type and its tab kind.
 */
import { effectScope } from 'vue'
import { describe, expect, it } from 'vitest'
import { NOTE_TYPE } from '@numen/plugin-sdk'
import { viewOn } from '../fixtures'
import { createNodeIdMap } from '../lib/nodeIdMap'
import { usePlexNoteKinds } from './usePlexNoteKinds'

const setUp = () => {
  const { view } = viewOn('Root.md', ['Sample.md', 'Form.md'], {
    'Sample.md': 'sample',
    'Form.md': 'form',
  })
  const map = createNodeIdMap()
  const kinds = effectScope().run(() => usePlexNoteKinds(view, map))!
  const read = (node: string) => [kinds.getType(node), kinds.getTabKind(node)]
  return { ...kinds, view, map, read }
}

describe('the type and the tab kind of a note', () => {
  it('are what the core reports for the note of the node', () => {
    const one = setUp()

    expect(one.read(one.map.getNodeId('Sample.md'))).toStrictEqual(['sample', 'sample'])
    expect(one.read(one.map.getNodeId('Form.md'))).toStrictEqual(['form', 'form'])
    expect(one.read(one.map.getNodeId('Root.md'))).toStrictEqual([NOTE_TYPE, undefined])
  })

  it('are those of an ordinary note for a node the picture never drew', () => {
    expect(setUp().read('nowhere')).toStrictEqual([NOTE_TYPE, undefined])
  })

  it('stay once the note has left the picture', async () => {
    const one = setUp()
    const sample = one.map.getNodeId('Sample.md')

    await one.view.go('Other.md')

    expect(one.read(sample)).toStrictEqual(['sample', 'sample'])
  })

  it('follow a file that was moved while its note was away', async () => {
    const one = setUp()
    const sample = one.map.getNodeId('Sample.md')
    await one.view.go('Other.md')

    const renames = [{ from: 'Sample.md', to: 'Moved.md' }]
    one.map.updateRenamedNodes(renames)
    one.followMoves(renames)

    expect(one.read(sample)).toStrictEqual(['sample', 'sample'])
  })
})

/**
 * What a gesture on a node or a drop over the picture writes into the vault, and where the plex
 * goes after it. A note created from a node other than the focus is drawn only from that node.
 */
import { describe, expect, it } from 'vitest'
import { openTab } from '../fixtures/plexTab'
import { WORDS as words } from '../words'

describe('a note made from a node', () => {
  it('remains the plex on the node it was made from', async () => {
    const one = openTab('Root.md', ['Child.md'])

    await one.state.nodes.addNode(one.findNode('Child.md'), 'child')

    expect(one.made).toEqual([['Child.md', 'child']])
    expect(one.went).toEqual(['Child.md'])
  })

  it('leaves the plex where it is when that node is the focus', async () => {
    const one = openTab('Root.md')

    await one.state.nodes.addNode(one.findNode('Root.md'), 'child')

    expect(one.went).toEqual(['Root.md'])
    expect(one.state.canvas.view.here.value).toBe('Root.md')
  })

  it('travels nowhere when the vault made nothing', async () => {
    const one = openTab('Root.md', ['Child.md'], { takes: false })

    await one.state.nodes.addNode(one.findNode('Child.md'), 'parent')

    expect(one.went).toEqual([])
  })

  it('opens a quick link at the place the line was dropped', async () => {
    const one = openTab('Root.md', ['Child.md'])
    const from = one.findNode('Child.md')

    await one.state.nodes.addNode(from, 'child', { x: 450, y: 320 })

    expect(one.state.quickLink.quickLink.value).toStrictEqual({
      from,
      relation: 'child',
      at: { x: 450, y: 320 },
    })
    expect(one.made).toStrictEqual([])
  })
})

describe('two notes a line was drawn between', () => {
  it('remains the plex on the note the line was drawn from', async () => {
    const one = openTab('Root.md', ['Child.md', 'Other.md'])

    await one.state.nodes.joinNodes(one.findNode('Child.md'), one.findNode('Other.md'), 'jump')

    expect(one.joined).toEqual([['Child.md', 'Other.md', 'jump']])
    expect(one.went).toEqual(['Child.md'])
  })

  it('travels nowhere when nothing was written', async () => {
    const one = openTab('Root.md', ['Child.md'], { takes: false })

    await one.state.nodes.joinNodes(one.findNode('Child.md'), one.findNode('Root.md'), 'jump')

    expect(one.went).toEqual([])
  })

  it('shows the note the line was drawn to only when linking activates', async () => {
    const off = openTab('Root.md', ['Other.md'])
    const on = openTab('Root.md', ['Other.md'], { settings: { activateLinked: true } })

    await off.state.nodes.joinNodes(off.findNode('Root.md'), off.findNode('Other.md'), 'jump')
    await on.state.nodes.joinNodes(on.findNode('Root.md'), on.findNode('Other.md'), 'jump')

    expect(off.went).toStrictEqual(['Root.md'])
    expect(on.went).toStrictEqual(['Other.md'])
  })
})

describe('a node opened', () => {
  it('opens its note here unless told where', () => {
    const one = openTab('Root.md', ['Child.md'])

    one.state.nodes.openNode(one.findNode('Child.md'))

    expect(one.opened).toStrictEqual([['Child.md', 'Child', 'current']])
  })
})

describe('notes dragged in and dropped over the picture', () => {
  it('writes the link into the note the plex relies on, naming the dragged one second', async () => {
    const one = openTab('Root.md', ['Child.md'])

    await one.state.nodes.dropNodes(['physics/Entropy.md'], 'child')

    expect(one.joined).toEqual([['Root.md', 'physics/Entropy.md', 'child']])
    expect(one.went).toEqual(['Root.md'])
  })

  it('writes one for each of them, to the one note in the one relation', async () => {
    const one = openTab('Root.md')

    await one.state.nodes.dropNodes(['Entropy.md', 'Kelvin.md', 'Heat.md'], 'child')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'child'],
      ['Root.md', 'Kelvin.md', 'child'],
      ['Root.md', 'Heat.md', 'child'],
    ])
    expect(one.went).toEqual(['Root.md'])
  })

  it('takes the relation the drag named, whichever it was', async () => {
    const one = openTab('Root.md')

    await one.state.nodes.dropNodes(['Entropy.md'], 'parent')
    await one.state.nodes.dropNodes(['Heat.md'], 'jump')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'parent'],
      ['Root.md', 'Heat.md', 'jump'],
    ])
  })

  it('writes the rest where one of them failed, and says which stayed', async () => {
    const one = openTab('Root.md')
    one.notJoinedPaths.add('Kelvin.md')

    await one.state.nodes.dropNodes(['Entropy.md', 'Kelvin.md', 'Heat.md'], 'child')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'child'],
      ['Root.md', 'Kelvin.md', 'child'],
      ['Root.md', 'Heat.md', 'child'],
    ])
    expect(one.messages).toEqual([`${words.notJoined} Kelvin`])
    expect(one.went).toEqual(['Root.md'])
  })

  it('says every one of them where the vault would write none, and travels nowhere', async () => {
    const one = openTab('Root.md', [], { takes: false })

    await one.state.nodes.dropNodes(['Entropy.md', 'Heat.md'], 'child')

    expect(one.messages).toEqual([`${words.notJoined} Entropy, Heat`])
    expect(one.went).toEqual([])
  })

  it('joins nothing where the plex has nowhere to stand', async () => {
    const one = openTab('')

    await one.state.nodes.dropNodes(['Entropy.md'], 'child')

    expect(one.joined).toEqual([])
    expect(one.messages).toEqual([])
  })

  it('leaves the note the plex relies on out, and joins the rest', async () => {
    const one = openTab('Root.md')

    await one.state.nodes.dropNodes(['Root.md', 'Entropy.md'], 'child')

    expect(one.joined).toEqual([['Root.md', 'Entropy.md', 'child']])
    expect(one.messages).toEqual([])
  })
})

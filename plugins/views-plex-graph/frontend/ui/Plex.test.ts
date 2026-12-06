/**
 * What the component does, not where it puts things. The negatives matter
 * most here: they are what fails silently and still looks right.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import Plex from './Plex.vue'
import { DEFAULT_OPTIONS, type Size } from '../lib/layout/arrange'
import { getOptionsForType } from '../plex/model/sizing/plexScale'
import type { Viewport } from '@numen/ui'
import { build } from '../lib/layout/fixtures/build'
import { fixedViewport } from '../lib/layout/fixtures/viewport'
import { graphs } from '../lib/layout/fixtures/graphs'
import { stubClock } from '../fixtures/clock'
import type { PlexGraph } from '../lib/plexGraph'

const mountPlex = async (props: Partial<InstanceType<typeof Plex>['$props']> = {}) => {
  const plex = mount(Plex, {
    props: {
      graph: graphs.typical,
      viewport: fixedViewport,
      ...props,
      look: { duration: 0, ...props.look },
    },
    attachTo: document.body,
  })
  await nextTick()
  return plex
}

describe('choosing a node', () => {
  it('returns the identifier it was given, untouched', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="Domain"]').trigger('click')
    expect(plex.emitted('activate')).toStrictEqual([['child-0']])
  })

  it('says nothing when the focus itself is clicked', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="Hexagonal architecture"]').trigger('click')
    expect(plex.emitted('activate')).toBeUndefined()
  })

  it('answers Enter and Space, and nothing else', async () => {
    const plex = await mountPlex()
    const node = plex.get('[aria-label^="Domain"]')

    await node.trigger('keydown', { key: 'Enter' })
    await node.trigger('keydown', { key: ' ' })
    await node.trigger('keydown', { key: 'a' })
    await node.trigger('keydown', { key: 'Escape' })

    expect(plex.emitted('activate')).toStrictEqual([['child-0'], ['child-0']])
  })
})

describe('asking for a node on its own', () => {
  it('returns the identifier and where it is to be drawn', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="Domain"]').trigger('dblclick')
    expect(plex.emitted('show')).toStrictEqual([['child-0', 'current']])
  })

  it('says alongside when the modifier was retained, which is read at the node', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="Domain"]').trigger('dblclick', { altKey: true })
    expect(plex.emitted('show')).toStrictEqual([['child-0', 'split']])
  })

  it('is answered by the focus, which cannot be travelled to at all', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="Hexagonal architecture"]').trigger('dblclick')

    const request = plex.emitted('show') as [string, string][]
    expect(request[0]?.[1]).toBe('current')
    expect(plex.emitted('activate')).toBeUndefined()
  })

  it('travels there as well, because a double click is two clicks', async () => {
    const plex = await mountPlex()
    const node = plex.get('[aria-label^="Domain"]')

    await node.trigger('click')
    await node.trigger('click')
    await node.trigger('dblclick')

    expect(plex.emitted('activate')).toStrictEqual([['child-0'], ['child-0']])
    expect(plex.emitted('show')).toStrictEqual([['child-0', 'current']])
  })

  it('answers Shift and a press, and leaves a press on its own to travelling', async () => {
    const plex = await mountPlex()
    const node = plex.get('[aria-label^="Domain"]')

    await node.trigger('keydown', { key: 'Enter', shiftKey: true })
    await node.trigger('keydown', { key: ' ', shiftKey: true, altKey: true })
    await node.trigger('keydown', { key: 'Enter' })

    expect(plex.emitted('show')).toStrictEqual([
      ['child-0', 'current'],
      ['child-0', 'split'],
    ])
    expect(plex.emitted('activate')).toStrictEqual([['child-0']])
  })
})

describe('what a screen reader and a keyboard are given', () => {
  it('makes every node reachable by tab, the focus included', async () => {
    // The focus cannot be chosen but is still a stop: a menu is requested from
    // wherever the keyboard is.
    const plex = await mountPlex()
    expect(plex.findAll('.plex__node[tabindex="0"]')).toHaveLength(graphs.typical.nodes.length)
    expect(plex.findAll('.plex__node[tabindex="-1"]')).toHaveLength(0)
  })

  it('names a node by its title and its relation', async () => {
    const plex = await mountPlex()
    expect(plex.find('[aria-label="Domain, child"]').exists()).toBe(true)
    expect(plex.find('[aria-label="Software architecture, parent"]').exists()).toBe(true)
    expect(plex.find('[aria-label="Onion architecture, jump"]').exists()).toBe(true)
  })

  it('still names a node whose title is empty', async () => {
    const plex = await mountPlex({ graph: graphs.awkwardLabels })
    expect(plex.find('[aria-label="Untitled, child"]').exists()).toBe(true)
  })

  it('keeps the full title in the accessible name when the box truncates it', async () => {
    const long = 'Supercalifragilisticexpialidociousandthensomemore'
    const plex = await mountPlex({ graph: graphs.awkwardLabels })
    expect(plex.find(`[aria-label="${long}, child"]`).exists()).toBe(true)
  })
})

describe('what did not fit', () => {
  // More of two relations than any window holds.
  const many = build('A node', { child: 300, jump: 300 })

  it('says so and not hiding it', async () => {
    const plex = await mountPlex({ graph: many })
    const status = plex.get('[role="status"]').text()

    // How much fits depends on the window, so the sentence is checked against what
    // was rendered and not against a hard-coded number.
    const countDrawnRelations = (relation: string) =>
      plex
        .findAll('.plex__node')
        .filter((n) => n.attributes('aria-label')?.endsWith(`, ${relation}`)).length

    expect(status).toContain(`${300 - countDrawnRelations('child')} children`)
    expect(status).toContain(`${300 - countDrawnRelations('jump')} jumps`)
    expect(status).toContain('not shown')
  })

  it('says nothing when everything fits', async () => {
    expect((await mountPlex()).find('[role="status"]').exists()).toBe(false)
  })

  it('passes the counts over, so the words are not the plex to choose', async () => {
    // Knowing English is the same mistake as knowing the domain, one step down.
    const plex = mount(Plex, {
      props: { graph: many, look: { duration: 0 }, viewport: fixedViewport },
      slots: {
        overflow: `<template #default="{ overflow }">спрятано: {{ overflow.length }}</template>`,
      },
    })
    await nextTick()
    expect(plex.get('[role="status"]').text()).toBe('спрятано: 2')
  })

  it('can be kept quiet by a slot that draws nothing', async () => {
    const plex = mount(Plex, {
      props: { graph: graphs.overcrowded, look: { duration: 0 }, viewport: fixedViewport },
      slots: { overflow: '<span class="hushed" />' },
    })
    await nextTick()
    expect(plex.get('[role="status"]').text()).toBe('')
  })
})

describe('how wide a box is drawn', () => {
  const boxes = (plex: Awaited<ReturnType<typeof mountPlex>>) =>
    plex.findAll('.plex__node--child .plex__box').map((box) => box.attributes('width'))

  /** The type the page is set in, which a theme may rewrite at any moment. */
  let theme = { size: 13, gap: 6, label: 10 }

  const readThemeType = () => ({
    font: `${theme.size}px Test Sans`,
    labelFont: `${theme.label}px Test Sans`,
    gap: theme.gap,
  })

  /**
   * A canvas that measures by the character, seven pixels each at 13 pixels and more in a
   * larger type. jsdom has none of its own.
   */
  const stubCanvas = () => {
    vi.stubGlobal('CanvasRenderingContext2D', class {})
    const context = {
      font: '',
      measureText: (text: string) =>
        ({
          width: (text.length * 7 * (Number.parseFloat(context.font) || 13)) / 13,
        }) as TextMetrics,
    }
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
      context as unknown as CanvasRenderingContext2D,
    )
  }

  /** A window that reports a size change when a test triggers it. */
  const stubObserver = (): (() => void)[] => {
    const rings: (() => void)[] = []

    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private readonly ring: ResizeObserverCallback) {}
        observe() {
          rings.push(() => this.ring([], this as unknown as ResizeObserver))
        }
        disconnect = vi.fn()
      },
    )

    return rings
  }

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    theme = { size: 13, gap: 6, label: 10 }
    document.body.replaceChildren()
  })

  it('is the widest a box gets where there is nothing to measure with', async () => {
    // jsdom has no canvas, as a page rendered on a server has none.
    for (const width of boxes(await mountPlex())) {
      expect(width).toBe(String(DEFAULT_OPTIONS.nodeSize.width))
    }
  })

  it('follows the title where there is, from the first render on', async () => {
    // Measured before the first arrangement, so nothing is drawn at a width it
    // then has to leave: the reader is never shown a box shrinking into place.
    stubCanvas()

    const plex = await mountPlex({ look: { duration: 400 }, readType: readThemeType })
    const painted = boxes(plex)

    expect(new Set(painted).size).toBeGreaterThan(1)
    expect(painted).not.toContain(String(DEFAULT_OPTIONS.nodeSize.width))

    await nextTick()
    expect(boxes(plex)).toStrictEqual(painted)
    expect(plex.vm.isMoving).toBe(false)
  })

  it('remains still while the type it was measured in remains', async () => {
    // The box of the plex's own type is observed, and measured again whenever the
    // window reports it may have moved.
    stubCanvas()
    const rings = stubObserver()

    const plex = await mountPlex({ look: { duration: 400 }, readType: readThemeType })
    const painted = boxes(plex)

    for (const ring of rings) ring()
    await nextTick()

    expect(boxes(plex)).toStrictEqual(painted)
    expect(plex.vm.isMoving).toBe(false)
  })

  it('measures again when a theme changes the type under it', async () => {
    // A theme is applied by rewriting a style element, with nothing remounted.
    // Every box then holds a title set in a type the plex has not measured.
    stubCanvas()
    const rings = stubObserver()

    const plex = await mountPlex({ readType: readThemeType })
    const painted = boxes(plex)

    theme = { ...theme, size: 26 }
    for (const ring of rings) ring()
    await nextTick()

    const measured = boxes(plex)
    expect(measured).not.toStrictEqual(painted)
    for (const [at, width] of measured.entries()) {
      expect(Number(width)).toBeGreaterThan(Number(painted[at]))
    }
  })
})

describe('being given the next graph', () => {
  it('arrives at once when there is no movement to make', async () => {
    const plex = await mountPlex()
    expect(plex.find('[aria-label^="Domain"]').exists()).toBe(true)

    await plex.setProps({ graph: graphs.leaf })
    expect(plex.find('[aria-label^="Domain"]').exists()).toBe(false)
    expect(plex.find('[aria-label="Inbox, parent"]').exists()).toBe(true)
  })

  it('sets off and not jumping when it has time to move', async () => {
    const plex = await mountPlex({ look: { duration: 400 } })
    await plex.setProps({ graph: graphs.leaf })

    // Still showing the old picture: on its way, not replaced.
    expect(plex.find('[aria-label^="Domain"]').exists()).toBe(true)
    expect(plex.vm.isMoving).toBe(true)
  })

  it('remains still when it has nowhere left to go', async () => {
    const plex = await mountPlex()
    await plex.setProps({ graph: graphs.leaf })
    expect(plex.vm.isMoving).toBe(false)
  })

  it('re-aims at the newest graph and not queueing them', async () => {
    const plex = await mountPlex({ look: { duration: 400 } })
    await plex.setProps({ graph: graphs.leaf })
    await plex.setProps({ graph: graphs.root })
    await plex.setProps({ graph: graphs.diamond, look: { duration: 0 } })

    // Four clicks in a second end at the fourth, not at a queue of three.
    expect(plex.find('[aria-label^="Recursive CTE"]').exists()).toBe(true)
    expect(plex.vm.isMoving).toBe(false)
  })
})

describe('how much room the plex has', () => {
  /** A window of the size a test names, whatever the machine laid out. */
  const createViewport = (size: Size): Viewport => ({
    watch: (_of, took) => {
      took(size)
      return () => undefined
    },
    watchFreeSpace: (took) => {
      took(size)
      return () => undefined
    },
    watchWhole: () => () => undefined,
  })

  it('draws to the size it is handed', async () => {
    const plex = await mountPlex({ viewport: createViewport({ width: 900, height: 700 }) })
    await nextTick()
    expect(plex.get('svg').attributes('viewBox')).toBe('-450 -350 900 700')
  })

  it('draws the focus at the middle of a tall window at a larger interface size and hides nothing that fits', async () => {
    const plex = await mountPlex({
      graph: build('Thermodynamics', { parent: 2, child: 8, jump: 5, sibling: 4 }),
      options: getOptionsForType(15.6),
      viewport: createViewport({ width: 1570, height: 1440 }),
    })
    await nextTick()
    expect(plex.get('svg').attributes('viewBox')).toBe('-785 -720 1570 1440')
    expect(plex.get('[aria-label^="Thermodynamics"]').attributes('transform')).toBe(
      'translate(0 0)',
    )
    expect(plex.find('[role="status"]').exists()).toBe(false)
  })

  it('releases the watching when it is taken down', async () => {
    const stop = vi.fn()
    const plex = await mountPlex({
      viewport: {
        watch: () => stop,
        watchFreeSpace: () => () => undefined,
        watchWhole: () => () => undefined,
      },
    })
    plex.unmount()
    expect(stop).toHaveBeenCalledOnce()
  })
})

/** A focus with one parent and one child, the smallest plex with every kind of line. */
const FAMILY: PlexGraph = {
  nodes: [
    { id: 'focus', title: 'Watershed', relation: 'focus' },
    { id: 'parent-0', title: 'Hydrology', relation: 'parent' },
    { id: 'child-0', title: 'River delta', relation: 'child' },
  ],
  edges: [
    { from: 'parent-0', to: 'focus' },
    { from: 'focus', to: 'child-0' },
  ],
}

describe('Pill background', () => {
  it('draws no pill on any node when it is off, the focus included', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { showPills: false } })

    expect(plex.findAll('.plex__node')).toHaveLength(3)
    expect(plex.findAll('.plex__box')).toHaveLength(0)
  })

  it('draws every node as its title alone when it is off', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { showPills: false } })

    for (const node of plex.findAll('.plex__node')) {
      expect(node.findAll('.plex__dot')).toHaveLength(0)
      expect(node.find('.plex__title-text').exists()).toBe(true)
    }
    expect(plex.findAll('.plex__title-text').map((title) => title.text())).toStrictEqual(
      expect.arrayContaining(['Watershed', 'Hydrology', 'River delta']),
    )
  })

  it('draws the pills again once it is switched back on', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { showPills: false } })

    await plex.setProps({ look: { duration: 0, showPills: true } })

    expect(plex.findAll('.plex__box')).toHaveLength(3)
    expect(plex.findAll('.plex__dot')).toHaveLength(0)
  })

  it('still travels to a note pressed on its title when it is off', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { showPills: false } })

    await plex.get('[aria-label^="River delta"] .plex__title-text').trigger('click')

    expect(plex.emitted('activate')).toStrictEqual([['child-0']])
  })

  it('still asks for the menu of a note right-clicked on its title when it is off', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { showPills: false } })
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2 })

    plex.get('[aria-label^="Hydrology"] .plex__title-text').element.dispatchEvent(event)

    expect((plex.emitted('menu') as unknown[][] | undefined)?.map(([id]) => id)).toStrictEqual([
      'parent-0',
    ])
  })
})

describe('Highlight links of a hovered note', () => {
  const raised = (plex: Awaited<ReturnType<typeof mountPlex>>) =>
    plex.findAll('.plex__raised .plex__edge')

  it('lifts the edges of the note the pointer is over when it is on', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { highlightLinks: true } })

    await plex.get('[aria-label^="Hydrology"]').trigger('pointerenter')

    expect(raised(plex)).toHaveLength(1)
  })

  it('lifts nothing when it is off', async () => {
    const plex = await mountPlex({ graph: FAMILY, look: { highlightLinks: false } })

    await plex.get('[aria-label^="Hydrology"]').trigger('pointerenter')

    expect(raised(plex)).toHaveLength(0)
  })
})

describe('the pill padding and the focus size, measured', () => {
  const ONE_CHILD: PlexGraph = {
    nodes: [
      { id: 'focus', title: 'Port wine', relation: 'focus' },
      { id: 'child-0', title: 'Watershed ab', relation: 'child' },
    ],
    edges: [{ from: 'focus', to: 'child-0' }],
  }

  /** The theme's own padding, which the plex no longer takes. */
  const readThemeType = () => ({
    font: '13px Test Sans',
    labelFont: '10px Test Sans',
    padding: 10,
    gap: 6,
  })

  const stubCanvas = () => {
    vi.stubGlobal('CanvasRenderingContext2D', class {})
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      font: '',
      measureText: (text: string) => ({ width: text.length * 7 }) as TextMetrics,
    } as unknown as CanvasRenderingContext2D)
  }

  const getWidth = (plex: Awaited<ReturnType<typeof mountPlex>>, relation: string) =>
    Number(plex.get(`.plex__node--${relation} .plex__box`).attributes('width'))

  const getHeight = (plex: Awaited<ReturnType<typeof mountPlex>>, relation: string) =>
    Number(plex.get(`.plex__node--${relation} .plex__box`).attributes('height'))

  const mountWithMeasure = async (options: Record<string, unknown>) =>
    await mountPlex({ graph: ONE_CHILD, readType: readThemeType, options })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    document.body.replaceChildren()
  })

  it('widens a box by twice the difference in Pill padding, sides', async () => {
    stubCanvas()
    const narrow = getWidth(
      await mountWithMeasure({ padding: { inline: 4, block: 9.25 } }),
      'child',
    )
    const wide = getWidth(await mountWithMeasure({ padding: { inline: 20, block: 9.25 } }), 'child')

    expect(wide - narrow).toBeCloseTo(32, 6)
  })

  it('grows a short focus title in width and height, and leaves the neighbor as it was', async () => {
    stubCanvas()
    const small = await mountWithMeasure({ focusScale: 1 })
    const large = await mountWithMeasure({ focusScale: 2 })

    expect(getWidth(large, 'focus')).toBeCloseTo(2 * getWidth(small, 'focus'), 6)
    expect(getHeight(large, 'focus')).toBeCloseTo(2 * getHeight(small, 'focus'), 6)
    expect(getWidth(large, 'child')).toBe(getWidth(small, 'child'))
    expect(getHeight(large, 'child')).toBe(getHeight(small, 'child'))
  })
})

describe('Animation', () => {
  it('is moving just before the length it is given and has stopped at that length', async () => {
    const time = stubClock()
    const plex = await mountPlex({ look: { duration: 1000 }, behavior: { clock: time.clock } })

    await plex.setProps({ graph: graphs.leaf })
    time.tick(0)
    time.tick(900)
    expect(plex.vm.isMoving).toBe(true)

    time.tick(1000)
    await nextTick()
    expect(plex.vm.isMoving).toBe(false)
  })

  it('jumps to the next note with no movement at 0', async () => {
    const time = stubClock()
    const plex = await mountPlex({ look: { duration: 0 }, behavior: { clock: time.clock } })

    await plex.setProps({ graph: graphs.leaf })

    expect(plex.vm.isMoving).toBe(false)
    expect(plex.find('[aria-label="Inbox, parent"]').exists()).toBe(true)
    expect(plex.find('[aria-label^="Domain"]').exists()).toBe(false)
  })
})

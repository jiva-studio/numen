/**
 * The two views of the plugin as the plex draws them: the parents of a note above its node, and
 * its children and other related notes under it, read from a vault that answers like the core.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type { Component } from 'vue'
import type {
  JsonValue,
  LinkDirection,
  NoteGraph,
  NoteRelation,
  RelatedNote,
  VaultNotes,
} from '@numen/plugin-sdk'
import {
  createMockHostServices,
  createMockNoticeHost,
  createMockPluginContext,
  type MockCommandsHost,
} from '@numen/plugin-sdk/testing'
import { activate } from './index'

interface Neighbor {
  readonly path: string
  readonly relation: NoteRelation
  readonly direction?: LinkDirection
}

const getTitle = (path: string) => path.replace(/^.*\//, '').replace(/\.md$/, '')

const createVault = (initial: Readonly<Record<string, readonly Neighbor[]>>) => {
  let neighbors = initial
  let failing = false
  const calls: (readonly string[])[] = []
  const requests: [string, number | undefined][] = []
  const toRelated = (one: Neighbor, relatedTo?: string): RelatedNote => ({
    path: one.path,
    title: getTitle(one.path),
    relation: one.relation,
    ...(one.direction ? { direction: one.direction } : {}),
    type: 'note',
    ...(relatedTo ? { relatedTo } : {}),
  })
  const notes = {
    listRelatedNotes: async (paths: readonly string[], depth?: 1 | 2): Promise<NoteGraph[]> => {
      calls.push(paths)
      if (failing) throw new Error('the vault is not answering')
      return paths.map((path) => {
        requests.push([path, depth])
        const own = neighbors[path] ?? []
        const beyond =
          depth === 2
            ? own.flatMap((near) =>
                (neighbors[near.path] ?? [])
                  .filter((far) => far.path !== path)
                  .map((far) => toRelated(far, near.path)),
              )
            : []
        return {
          focus: { path, title: getTitle(path) },
          focusType: 'note',
          related: [...own.map((one) => toRelated(one)), ...beyond],
          noteConnections: [],
        }
      })
    },
  } as unknown as VaultNotes
  const change = (path: string, next: readonly Neighbor[]) => {
    neighbors = { ...neighbors, [path]: next }
  }
  const setFailing = (value: boolean) => {
    failing = value
  }
  return { notes, calls, requests, change, setFailing }
}

const PEAR = 'notes/Pear rows.md'

const ORCHARD: Record<string, readonly Neighbor[]> = {
  [PEAR]: [
    { path: 'notes/Orchard plan.md', relation: 'parent' },
    { path: 'notes/Garden plan.md', relation: 'parent' },
    { path: 'notes/Rootstock list.md', relation: 'child' },
    { path: 'notes/Grafting.md', relation: 'jump' },
    { path: 'notes/Quince.md', relation: 'sibling' },
    { path: 'notes/Pollination.md', relation: 'reference' },
  ],
}

const wrappers: VueWrapper[] = []

const setup = (
  neighbors: Readonly<Record<string, readonly Neighbor[]>> = ORCHARD,
  initialSettings: Record<string, JsonValue> = {},
) => {
  const vault = createVault(neighbors)
  const context = createMockPluginContext({
    pluginId: 'md.numen.views.plex.related.names',
    initialSettings,
  })
  const notices = createMockNoticeHost()
  const host = createMockHostServices({ notes: vault.notes, notices })
  activate(context, host)
  const getView = (id: string): Component => {
    const found = context.getRegisteredSlotViews().find((one) => one.id === id)
    expect(found, `the view ${id} is registered`).toBeDefined()
    return found!.component as Component
  }
  const show = async (id: string, path: string) => {
    const wrapper = mount(getView(id), { props: { path }, attachTo: document.body })
    wrappers.push(wrapper)
    await flushPromises()
    return wrapper
  }
  const getRuns = () => (host.ui.commands as MockCommandsHost).getRuns()
  return { context, host, vault, notices, show, getRuns }
}

const getNames = (wrapper: VueWrapper) =>
  wrapper.findAll('[role="button"], button').map((one) => one.text())

afterEach(() => {
  vi.useRealTimers()
  while (wrappers.length > 0) wrappers.pop()?.unmount()
  document.body.replaceChildren()
})

describe('the plugin', () => {
  it('registers the two views its manifest places in the plex', () => {
    const { context } = setup()

    expect(
      context
        .getRegisteredSlotViews()
        .map((one) => one.id)
        .sort(),
    ).toStrictEqual(['parents', 'related'])
  })
})

describe('the view above a node', () => {
  it('names the parents of the note, in the order the vault lists them', async () => {
    const { show } = setup()

    expect(getNames(await show('parents', PEAR))).toStrictEqual(['Orchard plan', 'Garden plan'])
  })

  it('names no child, jump, sibling or reference', async () => {
    const { show } = setup()
    const names = getNames(await show('parents', PEAR))

    expect(names).not.toContain('Rootstock list')
    expect(names).not.toContain('Grafting')
    expect(names).not.toContain('Quince')
    expect(names).not.toContain('Pollination')
  })

  it('draws nothing for a note with no parent', async () => {
    const { show } = setup({ [PEAR]: [{ path: 'notes/Rootstock list.md', relation: 'child' }] })

    expect(getNames(await show('parents', PEAR))).toStrictEqual([])
  })

  it('gives each name a label with its title, its relation and the title of the note', async () => {
    const { show } = setup()
    const labels = (await show('parents', PEAR))
      .findAll('[role="button"], button')
      .map((one) => one.attributes('aria-label'))

    expect(labels).toStrictEqual([
      'Orchard plan, parent of Pear rows',
      'Garden plan, parent of Pear rows',
    ])
  })
})

describe('the view under a node', () => {
  it('names the children, then the jumps, then the references of the note', async () => {
    const { show } = setup()

    expect(getNames(await show('related', PEAR))).toStrictEqual([
      'Rootstock list',
      'Grafting',
      'Pollination',
    ])
  })

  it('names no parent and no sibling', async () => {
    const { show } = setup()
    const names = getNames(await show('related', PEAR))

    expect(names).not.toContain('Orchard plan')
    expect(names).not.toContain('Quince')
  })

  it('reads the notes of the one it is given, and no note beyond them', async () => {
    const { show } = setup({
      ...ORCHARD,
      'notes/Rootstock list.md': [{ path: 'notes/Clones.md', relation: 'child' }],
    })

    expect(getNames(await show('related', PEAR))).not.toContain('Clones')
  })

  it('reads the notes related to the note with depth 1', async () => {
    const { show, vault } = setup()

    await show('related', PEAR)

    expect(vault.requests).toContainEqual([PEAR, 1])
    expect(vault.requests.every(([path]) => path === PEAR)).toBe(true)
  })

  it('draws the names of the new note when the node shows another note', async () => {
    const { show } = setup({
      ...ORCHARD,
      'notes/Quince.md': [{ path: 'notes/Jam.md', relation: 'child' }],
    })
    const wrapper = await show('related', PEAR)

    await wrapper.setProps({ path: 'notes/Quince.md' })
    await flushPromises()

    expect(getNames(wrapper)).toStrictEqual(['Jam'])
  })

  it('gives each name a button label with its title, its relation and the title of the note', async () => {
    const { show } = setup()
    const labels = (await show('related', PEAR))
      .findAll('[role="button"], button')
      .map((one) => one.attributes('aria-label'))

    expect(labels).toStrictEqual([
      'Rootstock list, child of Pear rows',
      'Grafting, jump from Pear rows',
      'Pollination, linked both ways with Pear rows',
    ])
  })
})

describe('choosing a name', () => {
  it('shows its note in the plex, as the command of the window does', async () => {
    const { show, getRuns } = setup()
    const wrapper = await show('related', PEAR)

    await wrapper.get('[aria-label="Rootstock list, child of Pear rows"]').trigger('click')

    expect(getRuns()).toHaveLength(1)
    expect(getRuns()[0]).toMatchObject({
      command: 'app:file.reveal',
      target: { path: 'notes/Rootstock list.md' },
      values: { kind: 'plex' },
    })
  })

  it('shows the note of a parent that is chosen above a node', async () => {
    const { show, getRuns } = setup()
    const wrapper = await show('parents', PEAR)

    await wrapper.get('[aria-label="Garden plan, parent of Pear rows"]').trigger('click')

    expect(getRuns().map((one) => [one.command, one.target?.path])).toStrictEqual([
      ['app:file.reveal', 'notes/Garden plan.md'],
    ])
  })

  it('runs nothing until a name is chosen', async () => {
    const { show, getRuns } = setup()

    await show('related', PEAR)

    expect(getRuns()).toStrictEqual([])
  })
})

describe('the setting Names per note', () => {
  const MANY: Record<string, readonly Neighbor[]> = {
    [PEAR]: Array.from({ length: 8 }, (_, index) => ({
      path: `notes/Leaf ${index + 1}.md`,
      relation: 'child' as const,
    })),
  }

  it('cuts the names to the number, keeping the first', async () => {
    const { show } = setup(MANY, { namesPerNote: 2 })

    expect(getNames(await show('related', PEAR))).toStrictEqual(['Leaf 1', 'Leaf 2'])
  })

  it('shows more names when the number is raised', async () => {
    const { context, show } = setup(MANY, { namesPerNote: 2 })
    const wrapper = await show('related', PEAR)

    context.setSetting('namesPerNote', 4)
    await flushPromises()

    expect(getNames(wrapper)).toStrictEqual(['Leaf 1', 'Leaf 2', 'Leaf 3', 'Leaf 4'])
  })
})

describe('the names while the vault changes', () => {
  const SETTLE_MS = 5000
  const WITH_COMPOST: readonly Neighbor[] = [
    ...ORCHARD[PEAR]!,
    { path: 'notes/Compost.md', relation: 'child' },
  ]

  const settle = async () => {
    await vi.advanceTimersByTimeAsync(SETTLE_MS)
    await flushPromises()
  }

  const setupDrawn = async (id = 'related') => {
    const rig = setup()
    const wrapper = await rig.show(id, PEAR)
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    return { ...rig, wrapper }
  }

  it('adds the name of a note linked to the note while its node is drawn', async () => {
    const { host, vault, wrapper } = await setupDrawn()

    vault.change(PEAR, WITH_COMPOST)
    host.events.emitVaultChange({ paths: [PEAR] })
    await settle()

    expect(getNames(wrapper)).toStrictEqual([
      'Rootstock list',
      'Compost',
      'Grafting',
      'Pollination',
    ])
  })

  it('adds the name when a related note of the node is the one that changed', async () => {
    const { host, vault, wrapper } = await setupDrawn()

    vault.change(PEAR, WITH_COMPOST)
    host.events.emitVaultChange({ paths: ['notes/Rootstock list.md'] })
    await settle()

    expect(getNames(wrapper)).toContain('Compost')
  })

  it('takes the name away of a link that was removed while the node is drawn', async () => {
    const { host, vault, wrapper } = await setupDrawn()

    vault.change(
      PEAR,
      ORCHARD[PEAR]!.filter((one) => one.path !== 'notes/Grafting.md'),
    )
    host.events.emitVaultChange({ paths: [PEAR] })
    await settle()

    expect(getNames(wrapper)).toStrictEqual(['Rootstock list', 'Pollination'])
  })

  it('updates the names above a node as well', async () => {
    const { host, vault, wrapper } = await setupDrawn('parents')

    vault.change(PEAR, [...ORCHARD[PEAR]!, { path: 'notes/Orchard map.md', relation: 'parent' }])
    host.events.emitVaultChange({ paths: [PEAR] })
    await settle()

    expect(getNames(wrapper)).toStrictEqual(['Orchard plan', 'Garden plan', 'Orchard map'])
  })

  it('updates the names above and under a node from one read', async () => {
    const { host, vault, show, wrapper: below } = await setupDrawn()
    const above = await show('parents', PEAR)
    const before = vault.requests.length

    vault.change(PEAR, [...WITH_COMPOST, { path: 'notes/Orchard map.md', relation: 'parent' }])
    host.events.emitVaultChange({ paths: [PEAR] })
    await settle()

    expect(getNames(above)).toStrictEqual(['Orchard plan', 'Garden plan', 'Orchard map'])
    expect(getNames(below)).toStrictEqual(['Rootstock list', 'Compost', 'Grafting', 'Pollination'])
    expect(vault.requests.length - before).toBe(1)
  })

  it('reads nothing for the nodes of a plex that was closed', async () => {
    const { host, vault, show, wrapper: below } = await setupDrawn()
    const above = await show('parents', PEAR)
    const before = vault.requests.length

    above.unmount()
    below.unmount()
    host.events.emitVaultChange({})
    await settle()

    expect(vault.requests.length).toBe(before)
  })

  it('keeps the names of another node as they are when only the first node changed', async () => {
    const { host, vault, show } = setup({
      ...ORCHARD,
      'notes/Quince.md': [{ path: 'notes/Jam.md', relation: 'child' }],
    })
    const pear = await show('related', PEAR)
    const quince = await show('related', 'notes/Quince.md')
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })

    vault.change(PEAR, WITH_COMPOST)
    host.events.emitVaultChange({ paths: [PEAR] })
    await settle()

    expect(getNames(pear)).toContain('Compost')
    expect(getNames(quince)).toStrictEqual(['Jam'])
  })
})

describe('the views of the nodes of a plex', () => {
  const LEAVES = Array.from({ length: 15 }, (_, index) => `notes/Leaf ${index + 1}.md`)

  const showLeaves = (show: ReturnType<typeof setup>['show']) =>
    Promise.all(LEAVES.flatMap((one) => [show('parents', one), show('related', one)]))

  it('read the notes of 15 nodes with one call of the vault', async () => {
    const { show, vault } = setup()

    await showLeaves(show)

    expect(vault.calls).toStrictEqual([LEAVES])
  })

  it('show one error when that call fails', async () => {
    const { show, vault, notices } = setup()
    vault.setFailing(true)

    await showLeaves(show)

    expect(notices.getShown()).toHaveLength(1)
  })

  it('name each its own side of the one answer', async () => {
    const { show, vault } = setup()

    const [above, below] = await Promise.all([show('parents', PEAR), show('related', PEAR)])

    expect(getNames(above)).toStrictEqual(['Orchard plan', 'Garden plan'])
    expect(getNames(below)).toStrictEqual(['Rootstock list', 'Grafting', 'Pollination'])
    expect(vault.requests).toHaveLength(1)
  })

  it('forget a note when their node shows another note', async () => {
    const { show, vault } = setup()
    const below = await show('related', PEAR)

    await below.setProps({ path: 'notes/Quince.md' })
    await flushPromises()
    await show('related', PEAR)

    expect(vault.requests.map(([path]) => path)).toStrictEqual([PEAR, 'notes/Quince.md', PEAR])
  })

  it('do not name the notes the plex draws as nodes', async () => {
    const { show } = setup()
    const above = await show('parents', PEAR)
    const below = await show('related', PEAR)

    await show('related', 'notes/Rootstock list.md')

    expect(getNames(above)).toStrictEqual(['Orchard plan', 'Garden plan'])
    expect(getNames(below)).toStrictEqual(['Grafting', 'Pollination'])
  })

  it('name a note again once its node leaves the plex', async () => {
    const { show } = setup()
    const below = await show('related', PEAR)
    const other = await show('related', 'notes/Rootstock list.md')
    expect(getNames(below)).toStrictEqual(['Grafting', 'Pollination'])

    other.unmount()
    await flushPromises()

    expect(getNames(below)).toStrictEqual(['Rootstock list', 'Grafting', 'Pollination'])
  })

  it('fill the place of a name that is drawn as a node with the next one', async () => {
    const { show } = setup(ORCHARD, { namesPerNote: 1 })
    const below = await show('related', PEAR)

    await show('related', 'notes/Rootstock list.md')

    expect(getNames(below)).toStrictEqual(['Grafting'])
  })
})

/** The icons of the shared set load on first use, slowly on a busy machine. */
const ICON_TIMEOUT_MS = 30_000

const getArrowCount = (wrapper: VueWrapper) => wrapper.findAll('button svg').length

describe('the setting Show the relation arrows', () => {
  const REFERENCES: Record<string, readonly Neighbor[]> = {
    [PEAR]: [
      { path: 'notes/Rootstock list.md', relation: 'child' },
      { path: 'notes/Grafting.md', relation: 'jump' },
      { path: 'notes/Pollination.md', relation: 'reference', direction: 'outgoing' },
    ],
  }

  it('draws an arrow before each name where nothing is set', async () => {
    const { show } = setup(REFERENCES)
    const wrapper = await show('related', PEAR)

    await vi.waitFor(() => expect(getArrowCount(wrapper)).toBe(3), { timeout: ICON_TIMEOUT_MS })
  })

  it('draws an arrow before each parent above a node', async () => {
    const { show } = setup()
    const wrapper = await show('parents', PEAR)

    await vi.waitFor(() => expect(getArrowCount(wrapper)).toBe(2), { timeout: ICON_TIMEOUT_MS })
  })

  it('draws no arrow while it is off, and still names each note', async () => {
    const { show } = setup(REFERENCES, { showRelationArrows: false })
    const wrapper = await show('related', PEAR)
    await flushPromises()

    expect(getArrowCount(wrapper)).toBe(0)
    expect(getNames(wrapper)).toStrictEqual(['Rootstock list', 'Grafting', 'Pollination'])
  })

  it('takes the arrows away when it is turned off, and brings them back when it is turned on', async () => {
    const { context, show } = setup(REFERENCES)
    const wrapper = await show('related', PEAR)
    await vi.waitFor(() => expect(getArrowCount(wrapper)).toBe(3), { timeout: ICON_TIMEOUT_MS })

    context.setSetting('showRelationArrows', false)
    await flushPromises()
    expect(getArrowCount(wrapper)).toBe(0)

    context.setSetting('showRelationArrows', true)
    await vi.waitFor(() => expect(getArrowCount(wrapper)).toBe(3), { timeout: ICON_TIMEOUT_MS })
  })

  it('shows the plex the note of a name that is chosen, with the arrows on or off', async () => {
    const { context, show, getRuns } = setup(REFERENCES)
    const wrapper = await show('related', PEAR)

    await wrapper.get('[aria-label="Grafting, jump from Pear rows"]').trigger('click')
    context.setSetting('showRelationArrows', false)
    await flushPromises()
    await wrapper.get('[aria-label="Grafting, jump from Pear rows"]').trigger('click')

    expect(getRuns().map((one) => one.target?.path)).toStrictEqual([
      'notes/Grafting.md',
      'notes/Grafting.md',
    ])
  })
})

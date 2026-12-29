/**
 * One tab of a kind a plugin registered, opened on the note last opened on the phone and moved with it.
 */
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, watch, type Ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { AnyTabKind } from '@numen/plugin-host'
import { usePluginTab } from './usePluginTab'

interface PlexState {
  path: string
}

function createPlexKind() {
  const opened: string[] = []
  const moved: string[] = []
  const closed: PlexState[] = []
  const kind: AnyTabKind = {
    kind: 'plex',
    pane: defineComponent({ setup: () => () => h('div') }),
    open: (path) => {
      opened.push(path)
      return { path }
    },
    address: {
      navigate: (state, path) => {
        moved.push(path)
        ;(state as PlexState).path = path
      },
    },
    events: {
      onClose: (state) => {
        closed.push(state as PlexState)
        return Promise.resolve(true)
      },
    },
  }
  return { kind, opened, moved, closed }
}

function showTab(kind: AnyTabKind | Ref<AnyTabKind | null>, initialPath: string | null) {
  const path = ref<string | null>(initialPath)
  const shownPath = ref<string | null>(null)
  const errors: unknown[] = []
  let tab!: ReturnType<typeof usePluginTab>
  const wrapper = mount(
    defineComponent({
      setup() {
        tab = usePluginTab(kind, path, shownPath)
        return () => h('div')
      },
    }),
    { global: { config: { errorHandler: (error) => errors.push(error) } } },
  )
  return { wrapper, path, shownPath, errors, getState: () => tab.state.value as PlexState }
}

describe('usePluginTab', () => {
  it('opens one tab of the kind on the note last opened', async () => {
    const plex = createPlexKind()
    const { wrapper, getState } = showTab(plex.kind, 'Cooking.md')
    await flushPromises()

    expect(plex.opened).toStrictEqual(['Cooking.md'])
    expect(getState()).toStrictEqual({ path: 'Cooking.md' })
    wrapper.unmount()
  })

  it('opens no tab while the note to show is not known yet', async () => {
    const plex = createPlexKind()
    const { wrapper, getState } = showTab(plex.kind, null)
    await flushPromises()

    expect(plex.opened).toStrictEqual([])
    expect(getState()).toBeNull()
    wrapper.unmount()
  })

  it('opens the tab on no note in a vault with none, and moves it to the first note made', async () => {
    const plex = createPlexKind()
    const { wrapper, path, getState } = showTab(plex.kind, '')
    await flushPromises()
    expect(plex.opened).toStrictEqual([''])

    path.value = 'First steps.md'
    await nextTick()
    await flushPromises()

    expect(plex.opened).toStrictEqual([''])
    expect(plex.moved).toStrictEqual(['First steps.md'])
    expect(getState()).toStrictEqual({ path: 'First steps.md' })
    wrapper.unmount()
  })

  it('moves the tab to the next note opened, without opening another', async () => {
    const plex = createPlexKind()
    const { wrapper, path, getState } = showTab(plex.kind, 'Cooking.md')
    await flushPromises()

    path.value = 'Bread.md'
    await nextTick()
    await flushPromises()

    expect(plex.opened).toStrictEqual(['Cooking.md'])
    expect(plex.moved).toStrictEqual(['Bread.md'])
    expect(getState()).toStrictEqual({ path: 'Bread.md' })
    wrapper.unmount()
  })

  it('reports as an error of the page a move the plugin fails', async () => {
    const plex = createPlexKind()
    const failing: AnyTabKind = {
      ...plex.kind,
      address: { navigate: () => Promise.reject(new Error('the plex lost the note')) },
    }
    const reports: (() => void)[] = []
    vi.stubGlobal('queueMicrotask', (report: () => void) => reports.push(report))
    const { wrapper, path } = showTab(failing, 'Cooking.md')
    await flushPromises()

    path.value = 'Bread.md'
    await nextTick()
    await flushPromises()
    vi.unstubAllGlobals()

    expect(reports).toHaveLength(1)
    expect(() => reports[0]?.()).toThrow('the plex lost the note')
    wrapper.unmount()
  })

  it('does not move the tab to the note it says it shows, and moves it back to the note it left', async () => {
    const plex = createPlexKind()
    const { wrapper, path, shownPath } = showTab(plex.kind, 'Cooking.md')
    await flushPromises()

    shownPath.value = 'Bread.md'
    path.value = 'Bread.md'
    await nextTick()
    path.value = 'Cooking.md'
    await nextTick()
    await flushPromises()

    expect(plex.moved).toStrictEqual(['Cooking.md'])
    wrapper.unmount()
  })

  it('closes the tab after the plex is unmounted', async () => {
    const plex = createPlexKind()
    const { wrapper } = showTab(plex.kind, 'Cooking.md')
    await flushPromises()

    wrapper.unmount()

    expect(plex.closed).toStrictEqual([{ path: 'Cooking.md' }])
  })

  it('names the tab by its kind and the count of tabs opened', async () => {
    const ids: string[] = []
    const kind: AnyTabKind = {
      kind: 'plex',
      pane: defineComponent({ setup: () => () => h('div') }),
      open: (path, id) => {
        ids.push(id)
        return { path }
      },
    }
    const { wrapper } = showTab(kind, 'Cooking.md')
    await flushPromises()

    expect(ids).toStrictEqual(['plex#1'])
    wrapper.unmount()
  })

  it('opens, moves and closes a tab of a kind with no address and no events', async () => {
    const opened: string[] = []
    const kind: AnyTabKind = {
      kind: 'plex',
      pane: defineComponent({ setup: () => () => h('div') }),
      open: (path) => {
        opened.push(path)
        return { path }
      },
    }
    const { wrapper, path, errors, getState } = showTab(kind, 'Cooking.md')
    await flushPromises()

    path.value = 'Bread.md'
    await flushPromises()
    wrapper.unmount()

    expect(opened).toStrictEqual(['Cooking.md'])
    expect(getState()).toBeNull()
    expect(errors).toStrictEqual([])
  })

  it('destroys the tab and stops its watchers once no kind is chosen', async () => {
    const destroyed: PlexState[] = []
    const watched = ref('Cooking.md')
    const seen: string[] = []
    const kind: AnyTabKind = {
      kind: 'plex',
      pane: defineComponent({ setup: () => () => h('div') }),
      open: (path) => {
        watch(watched, (value) => seen.push(value))
        return { path }
      },
      events: {
        onDestroy: (state) => {
          destroyed.push(state as PlexState)
        },
      },
    }
    const chosen = ref<AnyTabKind | null>(kind)
    const { wrapper } = showTab(chosen, 'Cooking.md')
    await flushPromises()
    watched.value = 'Bread.md'
    await flushPromises()

    chosen.value = null
    await flushPromises()
    watched.value = 'Soup.md'
    await flushPromises()

    expect(destroyed).toStrictEqual([{ path: 'Cooking.md' }])
    expect(seen).toStrictEqual(['Bread.md'])
    wrapper.unmount()
  })

  it('closes the tab of the kind before and opens one of the next kind', async () => {
    const plex = createPlexKind()
    const other = createPlexKind()
    const kind = ref<AnyTabKind | null>(plex.kind)
    const { wrapper } = showTab(kind, 'Cooking.md')
    await flushPromises()

    kind.value = { ...other.kind, kind: 'graph' }
    await flushPromises()

    expect(plex.closed).toStrictEqual([{ path: 'Cooking.md' }])
    expect(other.opened).toStrictEqual(['Cooking.md'])
    wrapper.unmount()
  })

  it('keeps the tab of a kind that cannot move on the note it opened', async () => {
    const kind: AnyTabKind = {
      kind: 'plex',
      pane: defineComponent({ setup: () => () => h('div') }),
      open: (path) => ({ path }),
      address: {},
    }
    const { wrapper, path, errors, getState } = showTab(kind, 'Cooking.md')
    await flushPromises()

    path.value = 'Bread.md'
    await flushPromises()

    expect(getState()).toStrictEqual({ path: 'Cooking.md' })
    expect(errors).toStrictEqual([])
    wrapper.unmount()
  })

  it('opens no tab and stops what it watched when the plugin fails to open it', async () => {
    const watched = ref('Cooking.md')
    const seen: string[] = []
    const kind: AnyTabKind = {
      kind: 'plex',
      pane: defineComponent({ setup: () => () => h('div') }),
      open: () => {
        watch(watched, (value) => seen.push(value))
        throw new Error('the plex has no graph')
      },
    }
    const { wrapper, path, errors, getState } = showTab(kind, null)
    path.value = 'Cooking.md'
    await flushPromises()

    watched.value = 'Bread.md'
    await flushPromises()

    expect(getState()).toBeNull()
    expect(seen).toStrictEqual([])
    expect(errors).toHaveLength(1)
    wrapper.unmount()
  })

  it('closes the tab and opens a new one when it is opened anew', async () => {
    const plex = createPlexKind()
    const opening = ref(1)
    const wrapper = mount(
      defineComponent({
        setup() {
          usePluginTab(plex.kind, '', null, opening)
          return () => h('div')
        },
      }),
    )
    await flushPromises()

    opening.value = 2
    await nextTick()

    expect(plex.opened).toStrictEqual(['', ''])
    expect(plex.closed).toHaveLength(1)
    wrapper.unmount()
  })
})

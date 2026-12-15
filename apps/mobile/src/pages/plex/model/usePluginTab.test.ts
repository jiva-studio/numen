/**
 * One tab of a kind a plugin registered, opened on the note last opened on the phone and moved with it.
 */
import { describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { AnyTabKind } from '@numen/plugin-loader'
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
        return true
      },
    },
  }
  return { kind, opened, moved, closed }
}

function showTab(kind: AnyTabKind, initialPath: string) {
  const path = ref(initialPath)
  let tab!: ReturnType<typeof usePluginTab>
  const wrapper = mount(
    defineComponent({
      setup() {
        tab = usePluginTab(kind, path)
        return () => h('div')
      },
    }),
  )
  return { wrapper, path, getState: () => tab.state.value as PlexState }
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

  it('closes the tab after the plex is unmounted', async () => {
    const plex = createPlexKind()
    const { wrapper } = showTab(plex.kind, 'Cooking.md')
    await flushPromises()

    wrapper.unmount()

    expect(plex.closed).toStrictEqual([{ path: 'Cooking.md' }])
  })
})
